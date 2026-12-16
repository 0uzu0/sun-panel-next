package lucky

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNormalizeFlattensEnabledReverseProxyRules(t *testing.T) {
	enabled := true
	disabled := false
	tls := true
	reverse := "reverseproxy"
	redirect := "redirect"
	rules := []apiRule{
		{
			RuleKey: "r1", Enable: &enabled, ListenPort: 443, EnableTLS: &tls,
			DefaultProxy: &apiSubRule{Key: "sub1", Remark: "NAS", WebServiceType: &reverse, Enable: &enabled,
				Domains: []string{"nas.example.com"}, Locations: []string{"192.168.1.10:5000"}},
			ProxyList: []apiSubRule{
				{Key: "sub2", Remark: "Old", WebServiceType: &reverse, Enable: &disabled,
					Domains: []string{"old.example.com"}, Locations: []string{"192.168.1.11:5000"}},
				{Key: "sub3", WebServiceType: &redirect, Enable: &enabled,
					Domains: []string{"jump.example.com"}, Locations: []string{"https://example.com"}},
			},
		},
		{RuleKey: "r2", Enable: &disabled, ProxyList: []apiSubRule{{Key: "x", Enable: &enabled, Domains: []string{"a.example.com"}, Locations: []string{"1.1.1.1"}}}},
	}
	out := Normalize(rules)
	if len(out) != 2 {
		t.Fatalf("expected 2 normalised rules, got %+v", out)
	}
	if out[0].RuleID != "r1:sub1" || out[0].Name != "NAS" || out[0].ServiceType != ServiceReverseProxy {
		t.Fatalf("unexpected first rule: %+v", out[0])
	}
	if out[0].ListenPort != 443 || out[0].EnableTLS == nil || !*out[0].EnableTLS {
		t.Fatalf("listen port/tls not carried: %+v", out[0])
	}
	if out[1].RuleID != "r1:sub3" || out[1].ServiceType != ServiceRedirect {
		t.Fatalf("unexpected second rule: %+v", out[1])
	}
}

func TestBuildExternalURLPrefersDomainPortThenListenPort(t *testing.T) {
	tls := true
	noTLS := false
	cases := []struct {
		domain   string
		baseURL  string
		port     int
		enable   *bool
		expected string
	}{
		{"nas.example.com", "http://192.168.1.5:16601", 443, &tls, "https://nas.example.com:443"},
		{"https://nas.example.com", "http://192.168.1.5:16601", 0, &noTLS, "http://nas.example.com:16601"},
		{"https://nas.example.com:8443", "http://192.168.1.5:16601", 443, &tls, "https://nas.example.com:8443"},
		{"http://192.168.1.9", "http://192.168.1.5:16601", 0, nil, "http://192.168.1.9:16601"},
		{"https://nas.example.com", "https://lucky.example.com", 0, &tls, "https://nas.example.com"},
	}
	for _, tc := range cases {
		got, err := BuildExternalURL(tc.domain, tc.baseURL, tc.port, tc.enable)
		if err != nil {
			t.Fatalf("%s: %v", tc.domain, err)
		}
		if got != tc.expected {
			t.Fatalf("%s: expected %s, got %s", tc.domain, tc.expected, got)
		}
	}
	if _, err := BuildExternalURL("", "http://x", 0, nil); err == nil {
		t.Fatal("expected error for empty domain")
	}
}

func TestBackendLocationURLAndDeriveCardName(t *testing.T) {
	if got := BackendLocationURL("192.168.1.10:5000"); got != "http://192.168.1.10:5000" {
		t.Fatalf("unexpected backend url: %s", got)
	}
	if got := BackendLocationURL("https://nas.local"); got != "https://nas.local" {
		t.Fatalf("unexpected backend url: %s", got)
	}
	cases := map[string]string{
		"nas.example.com":             "nas",
		"https://nas.example.com/app": "nas",
		"192.168.1.10":                "192.168.1.10",
		"192.168.1.10:8080":           "192.168.1.10",
	}
	for domain, want := range cases {
		if got := DeriveCardName(domain, ""); got != want {
			t.Fatalf("%s: expected %s, got %s", domain, want, got)
		}
	}
	if got := DeriveCardName("nas.example.com", "我的 NAS"); got != "我的 NAS" {
		t.Fatalf("remark should win, got %s", got)
	}
}

func TestFetchRulesSendsOpenTokenAndSurfacesErrors(t *testing.T) {
	var seenToken string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/webservice/rules" {
			http.NotFound(w, r)
			return
		}
		seenToken = r.Header.Get("openToken")
		io.WriteString(w, `{"ret":0,"ruleList":[{"RuleKey":"r1","Enable":true,"ListenPort":80,"DefaultProxy":{"Key":"s","Remark":"A","Domains":["a.example.com"],"Locations":["10.0.0.1"]}}]}`)
	}))
	defer srv.Close()
	rules, err := FetchRules(context.Background(), srv.URL, "secret")
	if err != nil {
		t.Fatal(err)
	}
	if seenToken != "secret" || len(rules) != 1 || rules[0].RuleID != "r1:s" {
		t.Fatalf("unexpected fetch result token=%q rules=%+v", seenToken, rules)
	}

	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"ret":1,"msg":"invalid token"}`)
	}))
	defer bad.Close()
	if _, err := FetchRules(context.Background(), bad.URL, "x"); err == nil || !strings.Contains(err.Error(), "invalid token") {
		t.Fatalf("expected api error, got %v", err)
	}
	if _, err := FetchRules(context.Background(), "ftp://x", "x"); err == nil {
		t.Fatal("expected error for non-http base url")
	}
}
