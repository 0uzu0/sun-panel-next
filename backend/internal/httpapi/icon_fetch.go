package httpapi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/html"
)

const (
	iconFetchTimeout       = 8 * time.Second
	iconFetchTotalTimeout  = 20 * time.Second
	iconFetchMaxRedirects  = 5
	iconFetchMaxCandidates = 12
	iconFetchPageLimit     = 256 << 10
	iconFetchDialTimeout   = 4 * time.Second
	iconFetchUserAgent     = "Sun-Panel-Next icon-fetch"
)

var (
	errIconFetchBlocked          = errors.New("icon fetch: target resolves to a loopback or reserved address")
	errIconFetchTooManyRedirects = errors.New("icon fetch: too many redirects")
	errIconFetchInvalidURL       = errors.New("icon fetch: invalid url")
	errIconFetchSVG              = errors.New("icon fetch: svg is not accepted")
	errIconFetchTooLarge         = errors.New("icon fetch: icon is larger than 512KB")
	errIconFetchUnsupported      = errors.New("icon fetch: unsupported icon type")
	errIconFetchNotFound         = errors.New("icon fetch: no usable icon found")
)

type iconFetchInput struct {
	URL string `json:"url" binding:"required,max=2048"`
}

// Fetch discovers and stores the icon of a website. It tries icons declared by
// the page (link rel=icon / apple-touch-icon / msapplication-TileImage) first
// and falls back to /favicon.ico. The fetch is explicit and authenticated, but
// still refuses loopback/link-local targets so a card URL can never be used to
// probe the host or a cloud metadata endpoint. Private LAN addresses remain
// allowed because self-hosted apps commonly expose their icons there.
func (h *IconHandler) Fetch(c *gin.Context) {
	if h.DB == nil || h.StorageDir == "" {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "icon_storage_unavailable"})
		return
	}
	var input iconFetchInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_icon_fetch_request", "message": "a website url is required"})
		return
	}
	target, err := parseIconFetchURL(input.URL)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_icon_url", "message": "please provide a valid http(s) website address"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), iconFetchTotalTimeout)
	defer cancel()
	data, err := h.fetchSiteIcon(ctx, target)
	if err != nil {
		status, code, message := iconFetchFailure(err)
		c.JSON(status, gin.H{"error": code, "message": message})
		return
	}
	response, created, failure := h.storeIcon(c, data, target.Hostname(), "icon.fetch")
	if failure != nil {
		writeIconStoreFailure(c, failure)
		return
	}
	if created {
		c.JSON(http.StatusCreated, response)
		return
	}
	c.JSON(http.StatusOK, response)
}

func parseIconFetchURL(raw string) (*url.URL, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return nil, errIconFetchInvalidURL
	}
	if !strings.Contains(value, "://") {
		value = "https://" + value
	}
	parsed, err := url.Parse(value)
	if err != nil {
		return nil, errIconFetchInvalidURL
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	if err := validateIconFetchRequestURL(parsed); err != nil {
		return nil, err
	}
	if len(parsed.String()) > 2048 {
		return nil, errIconFetchInvalidURL
	}
	parsed.Fragment = ""
	return parsed, nil
}

func validateIconFetchRequestURL(parsed *url.URL) error {
	if parsed == nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return errIconFetchInvalidURL
	}
	if parsed.User != nil || parsed.Host == "" || parsed.Hostname() == "" {
		return errIconFetchInvalidURL
	}
	return nil
}

func iconFetchFailure(err error) (int, string, string) {
	var netErr net.Error
	switch {
	case errors.Is(err, errIconFetchBlocked):
		return http.StatusBadRequest, "icon_fetch_blocked", "the address resolves to a loopback or reserved network and cannot be fetched"
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled),
		errors.As(err, &netErr) && netErr.Timeout():
		return http.StatusGatewayTimeout, "icon_fetch_timeout", "fetching the website icon timed out"
	case errors.Is(err, errIconFetchTooManyRedirects):
		return http.StatusBadRequest, "icon_fetch_failed", "too many redirects while fetching the website icon"
	case errors.Is(err, errIconFetchSVG):
		return http.StatusBadRequest, "svg_not_allowed", iconSVGMessage
	case errors.Is(err, errIconFetchTooLarge):
		return http.StatusBadRequest, "icon_too_large", iconTooLargeMessage
	case errors.Is(err, errIconFetchUnsupported):
		return http.StatusBadRequest, "unsupported_icon_type", "the website icon is not a png, jpeg, webp, gif, or ico image"
	case errors.Is(err, errIconFetchNotFound):
		return http.StatusNotFound, "icon_not_found", "no usable icon was found on the website"
	default:
		return http.StatusBadGateway, "icon_fetch_failed", "failed to fetch the website icon"
	}
}

func (h *IconHandler) fetchClient() *http.Client {
	if h.FetchClient != nil {
		return h.FetchClient
	}
	transport := &http.Transport{
		// A proxy would let the request escape the dial-time address guard.
		Proxy:                 nil,
		DialContext:           iconSafeDialContext,
		ForceAttemptHTTP2:     true,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 6 * time.Second,
		ExpectContinueTimeout: time.Second,
		DisableKeepAlives:     true,
	}
	return &http.Client{
		Transport: transport,
		Timeout:   iconFetchTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= iconFetchMaxRedirects {
				return errIconFetchTooManyRedirects
			}
			return validateIconFetchRequestURL(req.URL)
		},
	}
}

func iconSafeDialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	dialer := &net.Dialer{Timeout: iconFetchDialTimeout, KeepAlive: -1}
	if ip := net.ParseIP(host); ip != nil {
		if isBlockedIconFetchIP(ip) {
			return nil, fmt.Errorf("%w: %s", errIconFetchBlocked, host)
		}
		return dialer.DialContext(ctx, network, address)
	}
	addresses, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	var lastErr error
	allowed := false
	for _, item := range addresses {
		if item.IP == nil || isBlockedIconFetchIP(item.IP) {
			continue
		}
		allowed = true
		conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(item.IP.String(), port))
		if dialErr == nil {
			return conn, nil
		}
		lastErr = dialErr
	}
	if !allowed {
		if len(addresses) == 0 {
			return nil, fmt.Errorf("icon fetch: no address for %s", host)
		}
		return nil, fmt.Errorf("%w: %s", errIconFetchBlocked, host)
	}
	return nil, lastErr
}

func isBlockedIconFetchIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsInterfaceLocalMulticast() || ip.IsMulticast() {
		return true
	}
	if ip4 := ip.To4(); ip4 != nil {
		// 0.0.0.0/8 ("this network") and the limited broadcast address.
		if ip4[0] == 0 || ip4.Equal(net.IPv4bcast) {
			return true
		}
		// Shared address space (CGNAT), often hosts cloud metadata services,
		// plus IETF protocol assignments, benchmarking, and reserved space.
		if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
			return true
		}
		if (ip4[0] == 192 && ip4[1] == 0 && ip4[2] == 0) ||
			(ip4[0] == 198 && (ip4[1] == 18 || ip4[1] == 19)) || ip4[0] >= 240 {
			return true
		}
	}
	return false
}

func isIconFetchFatal(err error) bool {
	if errors.Is(err, errIconFetchBlocked) || errors.Is(err, errIconFetchTooManyRedirects) ||
		errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

func (h *IconHandler) fetchSiteIcon(ctx context.Context, target *url.URL) ([]byte, error) {
	client := h.fetchClient()
	finalURL, inline, links, pageErr := fetchIconPage(ctx, client, target)
	if pageErr != nil && isIconFetchFatal(pageErr) {
		return nil, pageErr
	}
	if len(inline) > 0 {
		return inline, nil
	}
	if finalURL == nil {
		finalURL = target
	}
	lastErr := pageErr
	seen := make(map[string]struct{}, len(links)+1)
	for _, candidate := range links {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		key := candidate.String()
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		data, err := fetchIconBytes(ctx, client, candidate)
		if err == nil {
			return data, nil
		}
		if isIconFetchFatal(err) {
			return nil, err
		}
		lastErr = preferIconFetchError(lastErr, err)
	}
	faviconURL := &url.URL{Scheme: finalURL.Scheme, Host: finalURL.Host, Path: "/favicon.ico"}
	if _, ok := seen[faviconURL.String()]; !ok {
		data, err := fetchIconBytes(ctx, client, faviconURL)
		if err == nil {
			return data, nil
		}
		if isIconFetchFatal(err) {
			return nil, err
		}
		lastErr = preferIconFetchError(lastErr, err)
	}
	if lastErr == nil {
		lastErr = errIconFetchNotFound
	}
	return nil, lastErr
}

func preferIconFetchError(previous, next error) error {
	if previous == nil || errors.Is(previous, errIconFetchNotFound) {
		return next
	}
	if iconFetchErrorRank(next) > iconFetchErrorRank(previous) {
		return next
	}
	return previous
}

func iconFetchErrorRank(err error) int {
	switch {
	case errors.Is(err, errIconFetchSVG):
		return 4
	case errors.Is(err, errIconFetchTooLarge):
		return 3
	case errors.Is(err, errIconFetchUnsupported):
		return 2
	case errors.Is(err, errIconFetchNotFound):
		return 1
	default:
		return 0
	}
}

func fetchIconPage(ctx context.Context, client *http.Client, target *url.URL) (*url.URL, []byte, []*url.URL, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return target, nil, nil, err
	}
	req.Header.Set("User-Agent", iconFetchUserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,image/*;q=0.9,*/*;q=0.8")
	resp, err := client.Do(req)
	if err != nil {
		return target, nil, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	finalURL := resp.Request.URL
	if finalURL == nil {
		finalURL = target
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
		return finalURL, nil, nil, nil
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, iconMaxBytes+1))
	if err != nil {
		return finalURL, nil, nil, err
	}
	oversized := int64(len(data)) > iconMaxBytes
	if oversized {
		data = data[:iconFetchPageLimit]
	}
	if len(data) == 0 {
		return finalURL, nil, nil, nil
	}
	if looksLikeSVG(data) {
		return finalURL, nil, nil, errIconFetchSVG
	}
	if _, _, ok := detectIconKind(data); ok {
		if oversized {
			return finalURL, nil, nil, errIconFetchTooLarge
		}
		return finalURL, data, nil, nil
	}
	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(contentType, "image/") {
		if oversized {
			return finalURL, nil, nil, errIconFetchTooLarge
		}
		return finalURL, nil, nil, errIconFetchUnsupported
	}
	return finalURL, nil, parseIconLinks(finalURL, data), nil
}

func fetchIconBytes(ctx context.Context, client *http.Client, candidate *url.URL) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, candidate.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", iconFetchUserAgent)
	req.Header.Set("Accept", "image/*,*/*;q=0.8")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
		return nil, errIconFetchNotFound
	}
	if resp.ContentLength > iconMaxBytes {
		return nil, errIconFetchTooLarge
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, iconMaxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > iconMaxBytes {
		return nil, errIconFetchTooLarge
	}
	if len(data) == 0 {
		return nil, errIconFetchNotFound
	}
	if looksLikeSVG(data) {
		return nil, errIconFetchSVG
	}
	if _, _, ok := detectIconKind(data); !ok {
		return nil, errIconFetchUnsupported
	}
	return data, nil
}

type iconLinkCandidate struct {
	url      *url.URL
	priority int
	size     int
}

func parseIconLinks(base *url.URL, data []byte) []*url.URL {
	if base == nil || len(data) == 0 {
		return nil
	}
	head := data
	if len(head) > 4096 {
		head = head[:4096]
	}
	lowerHead := strings.ToLower(string(head))
	if !strings.Contains(lowerHead, "<html") && !strings.Contains(lowerHead, "<!doctype") &&
		!strings.Contains(lowerHead, "<head") && !strings.Contains(lowerHead, "<link") {
		return nil
	}
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	effectiveBase := base
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == "base" {
			if href := strings.TrimSpace(htmlAttr(node, "href")); href != "" {
				if parsed, parseErr := url.Parse(href); parseErr == nil {
					resolved := base.ResolveReference(parsed)
					if validateIconFetchRequestURL(resolved) == nil {
						effectiveBase = resolved
					}
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(doc)

	candidates := make([]iconLinkCandidate, 0, 8)
	addCandidate := func(href string, priority, size int) {
		href = strings.TrimSpace(href)
		if href == "" {
			return
		}
		parsed, parseErr := url.Parse(href)
		if parseErr != nil {
			return
		}
		resolved := effectiveBase.ResolveReference(parsed)
		if validateIconFetchRequestURL(resolved) != nil {
			return
		}
		resolved.Fragment = ""
		candidates = append(candidates, iconLinkCandidate{url: resolved, priority: priority, size: size})
	}
	var collect func(*html.Node)
	collect = func(node *html.Node) {
		if node.Type == html.ElementNode {
			switch node.Data {
			case "link":
				if isIconRel(htmlAttr(node, "rel")) {
					rel := strings.ToLower(htmlAttr(node, "rel"))
					priority := 1
					if strings.Contains(rel, "apple-touch-icon") || strings.Contains(rel, "fluid-icon") {
						priority = 0
					}
					addCandidate(htmlAttr(node, "href"), priority, largestIconSize(htmlAttr(node, "sizes")))
				}
			case "meta":
				name := strings.ToLower(strings.TrimSpace(htmlAttr(node, "name")))
				if name == "msapplication-tileimage" {
					addCandidate(htmlAttr(node, "content"), 2, 0)
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			collect(child)
		}
	}
	collect(doc)
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].priority != candidates[j].priority {
			return candidates[i].priority < candidates[j].priority
		}
		return candidates[i].size > candidates[j].size
	})
	if len(candidates) > iconFetchMaxCandidates {
		candidates = candidates[:iconFetchMaxCandidates]
	}
	out := make([]*url.URL, 0, len(candidates))
	for _, candidate := range candidates {
		out = append(out, candidate.url)
	}
	return out
}

func htmlAttr(node *html.Node, key string) string {
	for _, attr := range node.Attr {
		if attr.Key == key {
			return attr.Val
		}
	}
	return ""
}

func isIconRel(rel string) bool {
	for _, token := range strings.Fields(strings.ToLower(rel)) {
		if token == "icon" || token == "apple-touch-icon" || token == "apple-touch-icon-precomposed" || token == "fluid-icon" {
			return true
		}
	}
	return false
}

func largestIconSize(raw string) int {
	largest := 0
	for _, field := range strings.Fields(raw) {
		if strings.EqualFold(field, "any") {
			continue
		}
		parts := strings.FieldsFunc(field, func(r rune) bool { return r == 'x' || r == 'X' })
		if len(parts) != 2 {
			continue
		}
		width, err := strconv.Atoi(parts[0])
		if err != nil {
			continue
		}
		if _, err := strconv.Atoi(parts[1]); err != nil {
			continue
		}
		if width > largest && width <= 4096 {
			largest = width
		}
	}
	return largest
}
