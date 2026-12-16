// Package lucky talks to the Lucky reverse-proxy OpenAPI and normalises its
// web service rules into the card fields sun-panel-next stores.
package lucky

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ServiceType mirrors Lucky's WebServiceType values. Only reverseproxy rules
// become navigation cards; the others are parsed so they can be skipped.
type ServiceType string

const (
	ServiceReverseProxy ServiceType = "reverseproxy"
	ServiceRedirect     ServiceType = "redirect"
	ServiceURLJump      ServiceType = "urljump"
)

// Rule is one normalised web service rule of a Lucky reverse-proxy entry.
type Rule struct {
	RuleID          string      `json:"rule_id"`
	Name            string      `json:"name"`
	FrontendDomain  string      `json:"frontend_domain"`
	BackendLocation string      `json:"backend_location"`
	ServiceType     ServiceType `json:"service_type"`
	ListenPort      int         `json:"listen_port,omitempty"`
	EnableTLS       *bool       `json:"enable_tls,omitempty"`
}

const fetchTimeout = 10 * time.Second

type apiResponse struct {
	Ret      *int      `json:"ret"`
	Msg      string    `json:"msg"`
	RuleList []apiRule `json:"ruleList"`
}

type apiRule struct {
	RuleKey      string       `json:"RuleKey"`
	Enable       *bool        `json:"Enable"`
	ListenPort   int          `json:"ListenPort"`
	EnableTLS    *bool        `json:"EnableTLS"`
	DefaultProxy *apiSubRule  `json:"DefaultProxy"`
	ProxyList    []apiSubRule `json:"ProxyList"`
}

type apiSubRule struct {
	Key            string   `json:"Key"`
	Remark         string   `json:"Remark"`
	WebServiceType *string  `json:"WebServiceType"`
	Enable         *bool    `json:"Enable"`
	Domains        []string `json:"Domains"`
	Locations      []string `json:"Locations"`
}

// FetchRules calls Lucky's OpenAPI with the given base URL and openToken and
// returns the normalised rule list.
func FetchRules(ctx context.Context, baseURL, openToken string) ([]Rule, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	parsed, err := url.Parse(base)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("lucky: base url must be http(s): %q", baseURL)
	}
	reqCtx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, base+"/api/webservice/rules", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("openToken", openToken)
	req.Header.Set("Accept", "application/json")
	client := &http.Client{Timeout: fetchTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("lucky api request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("lucky api responded with status %d", resp.StatusCode)
	}
	var body apiResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&body); err != nil {
		return nil, fmt.Errorf("lucky api response decode failed: %w", err)
	}
	if body.Ret == nil || *body.Ret != 0 {
		msg := strings.TrimSpace(body.Msg)
		if msg == "" {
			msg = "unknown error"
		}
		return nil, fmt.Errorf("lucky api error: %s", msg)
	}
	return Normalize(body.RuleList), nil
}

// Normalize flattens Lucky's rule/proxy-list shape into one Rule per enabled
// sub-rule, skipping rules without a frontend domain or backend location.
func Normalize(rules []apiRule) []Rule {
	out := make([]Rule, 0)
	for _, rule := range rules {
		ruleKey := strings.TrimSpace(rule.RuleKey)
		if ruleKey == "" || (rule.Enable != nil && !*rule.Enable) {
			continue
		}
		subRules := make([]apiSubRule, 0, len(rule.ProxyList)+1)
		if rule.DefaultProxy != nil {
			subRules = append(subRules, *rule.DefaultProxy)
		}
		subRules = append(subRules, rule.ProxyList...)
		for _, sub := range subRules {
			if sub.Enable != nil && !*sub.Enable {
				continue
			}
			frontend := firstNonEmpty(sub.Domains)
			backend := firstNonEmpty(sub.Locations)
			if frontend == "" || backend == "" {
				continue
			}
			serviceType, ok := parseServiceType(sub.WebServiceType)
			if !ok {
				continue
			}
			out = append(out, Rule{
				RuleID:          ruleKey + ":" + strings.TrimSpace(sub.Key),
				Name:            strings.TrimSpace(sub.Remark),
				FrontendDomain:  frontend,
				BackendLocation: backend,
				ServiceType:     serviceType,
				ListenPort:      rule.ListenPort,
				EnableTLS:       rule.EnableTLS,
			})
		}
	}
	return out
}

// BuildExternalURL turns a frontend domain into the URL a card should link to.
// An explicit scheme or port on the domain wins; otherwise the Lucky listen
// port and TLS flag decide.
func BuildExternalURL(frontendDomain, baseURL string, listenPort int, enableTLS *bool) (string, error) {
	domain := strings.TrimSpace(frontendDomain)
	if domain == "" {
		return "", fmt.Errorf("lucky: empty frontend domain")
	}
	raw := domain
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	du, err := url.Parse(raw)
	if err != nil || du.Hostname() == "" {
		return "", fmt.Errorf("lucky: invalid frontend domain %q", frontendDomain)
	}
	port := du.Port()
	if port == "" && listenPort > 0 {
		port = strconv.Itoa(listenPort)
	}
	if port == "" {
		if bu, err := url.Parse(strings.TrimSpace(baseURL)); err == nil {
			port = bu.Port()
		}
	}
	scheme := du.Scheme
	if scheme == "" {
		scheme = "https"
	}
	if enableTLS != nil {
		if *enableTLS {
			scheme = "https"
		} else {
			scheme = "http"
		}
	}
	host := du.Hostname()
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		host = "[" + host + "]"
	}
	if port != "" {
		return scheme + "://" + host + ":" + port, nil
	}
	return scheme + "://" + host, nil
}

// BackendLocationURL returns the backend location with an http scheme when the
// rule omits one, so it is a usable "内网" address.
func BackendLocationURL(raw string) string {
	v := strings.TrimSpace(raw)
	if v == "" {
		return ""
	}
	if !strings.Contains(v, "://") {
		return "http://" + v
	}
	return v
}

var ipPattern = regexp.MustCompile(`^\d+\.\d+\.\d+\.\d+$`)

// DeriveCardName picks the card title: the rule remark when present, otherwise
// the first label of the frontend domain (IP addresses are kept whole).
func DeriveCardName(frontendDomain, remark string) string {
	if name := strings.TrimSpace(remark); name != "" {
		return name
	}
	domain := strings.TrimSpace(frontendDomain)
	if i := strings.Index(domain, "://"); i >= 0 {
		domain = domain[i+3:]
	}
	if i := strings.IndexAny(domain, "/?#"); i >= 0 {
		domain = domain[:i]
	}
	if i := strings.IndexByte(domain, ':'); i >= 0 && !strings.HasPrefix(domain, "[") {
		domain = domain[:i]
	}
	if ipPattern.MatchString(domain) {
		return domain
	}
	if dot := strings.IndexByte(domain, '.'); dot > 0 {
		return domain[:dot]
	}
	return domain
}

func firstNonEmpty(values []string) string {
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func parseServiceType(value *string) (ServiceType, bool) {
	if value == nil {
		return ServiceReverseProxy, true
	}
	switch strings.TrimSpace(strings.ToLower(*value)) {
	case "", "reverseproxy":
		return ServiceReverseProxy, true
	case "redirect":
		return ServiceRedirect, true
	case "url", "urljump":
		return ServiceURLJump, true
	}
	return "", false
}
