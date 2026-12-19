package httpapi

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	// Caps keep one proxied request from exhausting the server or flooding the
	// browser with a huge payload.
	microAppNetworkBodyMax     = 64 << 10
	microAppNetworkHeaderMax   = 4 << 10
	microAppNetworkResponseMax = 1 << 20
	microAppNetworkTimeout     = 15 * time.Second
)

// microAppNetworkMethods is the closed set of HTTP methods a proxied request
// may use; TRACE and CONNECT never make sense for a widget.
var microAppNetworkMethods = map[string]struct{}{
	http.MethodGet: {}, http.MethodPost: {}, http.MethodPut: {},
	http.MethodPatch: {}, http.MethodDelete: {}, http.MethodHead: {},
	http.MethodOptions: {},
}

// microAppNetworkBlockedHeaders never travel from a micro app to the proxy:
// cookies are a browser credential concept the sandbox cannot own, and Host is
// always derived from the validated target URL.
var microAppNetworkBlockedHeaders = map[string]struct{}{
	"cookie": {},
	"host":   {},
}

type microAppNetworkInput struct {
	URL     string            `json:"url"`
	Method  string            `json:"method"`
	Headers map[string]string `json:"headers"`
	Body    string            `json:"body"`
}

type microAppNetworkResult struct {
	Status  int               `json:"status"`
	Headers map[string]string `json:"headers"`
	// Body is base64 so binary payloads (images, gzip responses) survive the
	// JSON bridge; empty for 204/304 and HEAD responses.
	Body string `json:"body"`
}

// microAppNetworkDialer refuses connections to loopback, link-local, private
// and unresolved ranges: the allowlist gates names, this gates the addresses
// those names resolve to (DNS rebinding, "api.example.com" -> 127.0.0.1).
func microAppNetworkDialContext(ctx context.Context, network, address string) (net.Conn, error) {
	var dialer net.Dialer
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	for _, ip := range ips {
		if ip.IP.IsLoopback() || ip.IP.IsLinkLocalUnicast() || ip.IP.IsLinkLocalMulticast() || ip.IP.IsPrivate() || ip.IP.IsUnspecified() {
			return nil, errors.New("micro_app_network_address_denied")
		}
	}
	return dialer.DialContext(ctx, network, net.JoinHostPort(host, port))
}

func microAppNetworkClient() *http.Client {
	return &http.Client{
		Timeout: microAppNetworkTimeout,
		Transport: &http.Transport{
			DialContext:           microAppNetworkDialContext,
			Proxy:                 nil,
			MaxIdleConns:          8,
			IdleConnTimeout:       30 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 10 * time.Second,
		},
	}
}

// microAppNewNetworkClient is an indirect call so tests can swap the client
// for one that reaches a local httptest server.
var microAppNewNetworkClient = microAppNetworkClient

// microAppNetworkHostAllowed reports whether host matches one allowlist entry.
// An entry ending in a wildcard label ("*.example.com") covers subdomains one
// level deep or more; an entry with an explicit port also pins the port,
// otherwise any port on the named host matches.
func microAppNetworkHostAllowed(host, port string, allowlist []string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for _, entry := range allowlist {
		patternHost := entry
		patternPort := ""
		if index := strings.LastIndex(entry, ":"); index > strings.LastIndex(entry, "]") && index > 0 {
			patternHost = entry[:index]
			patternPort = entry[index+1:]
		}
		if patternPort != "" && patternPort != port {
			continue
		}
		if strings.HasPrefix(patternHost, "*.") {
			suffix := patternHost[1:] // ".example.com"
			if host == patternHost[2:] || strings.HasSuffix(host, suffix) {
				return true
			}
			continue
		}
		if host == patternHost {
			return true
		}
	}
	return false
}

// NetworkProxy forwards one request from an installed, enabled package with the
// "network" permission to a host the manifest allowlisted. The response is
// buffered, capped and returned as JSON so the sandboxed iframe never talks to
// the network directly.
func (h *MicroAppHandler) NetworkProxy(c *gin.Context) {
	pkg, _, ok := h.microAppRequireInstall(c, "network")
	if !ok {
		return
	}
	var input microAppNetworkInput
	if err := c.ShouldBindJSON(&input); err != nil || strings.TrimSpace(input.URL) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
		return
	}
	parsed, err := url.Parse(input.URL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.Fragment != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "micro_app_network_domain_denied"})
		return
	}
	allowlist := decodeMicroAppNetworkDomains(pkg.NetworkDomains)
	port := parsed.Port()
	if port == "" {
		if parsed.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	if !microAppNetworkHostAllowed(parsed.Hostname(), port, allowlist) {
		c.JSON(http.StatusForbidden, gin.H{"error": "micro_app_network_domain_denied"})
		return
	}
	method := strings.ToUpper(strings.TrimSpace(input.Method))
	if method == "" {
		method = http.MethodGet
	}
	if _, ok := microAppNetworkMethods[method]; !ok || len(input.Body) > microAppNetworkBodyMax {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
		return
	}
	if method == http.MethodGet || method == http.MethodHead {
		input.Body = ""
	}
	request, err := http.NewRequestWithContext(c.Request.Context(), method, parsed.String(), strings.NewReader(input.Body))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
		return
	}
	if input.Body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	headerSize := 0
	for name, value := range input.Headers {
		key := http.CanonicalHeaderKey(strings.TrimSpace(name))
		lower := strings.ToLower(key)
		if _, blocked := microAppNetworkBlockedHeaders[lower]; blocked {
			continue
		}
		headerSize += len(key) + len(value)
		if headerSize > microAppNetworkHeaderMax {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
			return
		}
		request.Header.Set(key, value)
	}
	// Each redirect hop is re-checked against the same allowlist.
	request.Header.Set("Accept", "application/json, text/plain, */*")
	client := microAppNewNetworkClient()
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 {
			return errors.New("micro_app_network_too_many_redirects")
		}
		redirectPort := req.URL.Port()
		if redirectPort == "" {
			if req.URL.Scheme == "https" {
				redirectPort = "443"
			} else {
				redirectPort = "80"
			}
		}
		if req.URL.Scheme != "http" && req.URL.Scheme != "https" ||
			!microAppNetworkHostAllowed(req.URL.Hostname(), redirectPort, allowlist) {
			return errors.New("micro_app_network_domain_denied")
		}
		return nil
	}
	response, err := client.Do(request)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "micro_app_network_request_failed"})
		return
	}
	defer response.Body.Close()
	contentType := response.Header.Get("Content-Type")
	if response.ContentLength > microAppNetworkResponseMax ||
		(response.ContentLength == -1 && contentType != "" && !isMicroAppJSONContentType(contentType)) {
		c.JSON(http.StatusBadGateway, gin.H{"error": "micro_app_network_response_too_large"})
		return
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, microAppNetworkResponseMax+1))
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "micro_app_network_request_failed"})
		return
	}
	if len(body) > microAppNetworkResponseMax {
		c.JSON(http.StatusBadGateway, gin.H{"error": "micro_app_network_response_too_large"})
		return
	}
	headers := map[string]string{}
	for _, name := range []string{"Content-Type", "Content-Length", "ETag", "Last-Modified", "Cache-Control"} {
		if value := response.Header.Get(name); value != "" {
			headers[name] = value
		}
	}
	encoded := ""
	if len(body) > 0 && method != http.MethodHead && response.StatusCode != http.StatusNoContent && response.StatusCode != http.StatusNotModified {
		encoded = base64.StdEncoding.EncodeToString(body)
	}
	c.JSON(http.StatusOK, gin.H{"data": microAppNetworkResult{Status: response.StatusCode, Headers: headers, Body: encoded}})
}

func isMicroAppJSONContentType(contentType string) bool {
	media := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	return media == "application/json" ||
		strings.HasSuffix(media, "+json") ||
		media == "text/plain" ||
		media == "text/html" ||
		strings.HasPrefix(media, "text/")
}

// microAppNetworkAllowlistText is reserved for admin-facing messages about
// an app's proxy scope; see decodeMicroAppNetworkDomains for the raw list.
