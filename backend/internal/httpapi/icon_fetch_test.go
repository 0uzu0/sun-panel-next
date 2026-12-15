package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/0uzu0/sun-panel-next/backend/internal/database"
)

func iconFetchRequest(t *testing.T, env *iconTestEnv, uid uint, rawURL string) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(map[string]string{"url": rawURL})
	if err != nil {
		t.Fatal(err)
	}
	return env.request(t, http.MethodPost, "/api/v1/icons/fetch", body, uid)
}

func parseIPForIconTest(t *testing.T, raw string) net.IP {
	t.Helper()
	ip := net.ParseIP(raw)
	if ip == nil {
		t.Fatalf("invalid test address %q", raw)
	}
	return ip
}

func TestIconFetchStoresDeclaredIconAndDeduplicates(t *testing.T) {
	env := newIconTestEnv(t)
	iconBytes := iconPNGBytes(7)
	var iconHits atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/site/", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, `<html><head><base href="/assets/"><link rel="icon" href="site-icon.png"></head><body>site</body></html>`)
	})
	mux.HandleFunc("/assets/site-icon.png", func(w http.ResponseWriter, _ *http.Request) {
		iconHits.Add(1)
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(iconBytes)
	})
	mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, _ *http.Request) {
		http.NotFound(w, nil)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	env.handler.FetchClient = server.Client()
	siteURL := server.URL + "/site/"

	first := iconFetchRequest(t, env, 1, siteURL)
	if first.Code != http.StatusCreated {
		t.Fatalf("first fetch: status=%d body=%s", first.Code, first.Body.String())
	}
	firstBody := decodeIconBody(t, first)
	if got := firstBody["url"]; got != "/api/v1/uploads/icons/"+iconHashOf(iconBytes)+".png" {
		t.Fatalf("stored icon url=%v", got)
	}
	if got := firstBody["hash"]; got != iconHashOf(iconBytes) {
		t.Fatalf("stored icon hash=%v", got)
	}
	if _, err := os.Stat(filepath.Join(env.dir, iconHashOf(iconBytes)+".png")); err != nil {
		t.Fatalf("stored icon file: %v", err)
	}

	second := iconFetchRequest(t, env, 1, siteURL)
	if second.Code != http.StatusOK {
		t.Fatalf("second fetch: status=%d body=%s", second.Code, second.Body.String())
	}
	if got := decodeIconBody(t, second)["url"]; got != firstBody["url"] {
		t.Fatalf("deduplicated url=%v, want %v", got, firstBody["url"])
	}
	var count int64
	if err := env.db.Model(&database.IconAsset{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("icon assets=%d, want 1", count)
	}
	if iconHits.Load() != 2 {
		t.Fatalf("icon hits=%d, want 2", iconHits.Load())
	}
}

func TestIconFetchFallsBackToFaviconICO(t *testing.T) {
	env := newIconTestEnv(t)
	icoBytes := append([]byte{0, 0, 1, 0, 1, 0}, bytes.Repeat([]byte{9}, 24)...)
	mux := http.NewServeMux()
	mux.HandleFunc("/page", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, `<html><head><title>no icon links</title></head></html>`)
	})
	mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/x-icon")
		_, _ = w.Write(icoBytes)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	env.handler.FetchClient = server.Client()

	resp := iconFetchRequest(t, env, 1, server.URL+"/page")
	if resp.Code != http.StatusCreated {
		t.Fatalf("fetch: status=%d body=%s", resp.Code, resp.Body.String())
	}
	body := decodeIconBody(t, resp)
	if got := body["url"]; got != "/api/v1/uploads/icons/"+iconHashOf(icoBytes)+".ico" {
		t.Fatalf("favicon url=%v", got)
	}
}

func TestIconFetchValidationAndBlockedTargets(t *testing.T) {
	env := newIconTestEnv(t)
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		http.NotFound(w, nil)
	}))
	defer server.Close()
	env.handler.FetchClient = nil

	cases := []struct {
		name string
		body []byte
		code int
		err  string
	}{
		{"missing url", []byte(`{}`), http.StatusBadRequest, "invalid_icon_fetch_request"},
		{"not json", []byte(`{`), http.StatusBadRequest, "invalid_icon_fetch_request"},
		{"unsupported scheme", []byte(`{"url":"ftp://example.com/a"}`), http.StatusBadRequest, "invalid_icon_url"},
		{"userinfo", []byte(`{"url":"https://user:pass@example.com/"}`), http.StatusBadRequest, "invalid_icon_url"},
		{"loopback", []byte(`{"url":"` + server.URL + `/page"}`), http.StatusBadRequest, "icon_fetch_blocked"},
		{"localhost", []byte(`{"url":"http://localhost:1/page"}`), http.StatusBadRequest, "icon_fetch_blocked"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := env.request(t, http.MethodPost, "/api/v1/icons/fetch", tc.body, 1)
			if resp.Code != tc.code {
				t.Fatalf("status=%d body=%s", resp.Code, resp.Body.String())
			}
			if code, _ := decodeIconBody(t, resp)["error"].(string); code != tc.err {
				t.Fatalf("error code=%q body=%s", code, resp.Body.String())
			}
		})
	}
	if hits.Load() != 0 {
		t.Fatalf("blocked fetch reached target %d times", hits.Load())
	}
}

func TestIconFetchRejectsUnsafeCandidateTypes(t *testing.T) {
	env := newIconTestEnv(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/svg-page", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, `<html><head><link rel="icon" href="/icon.svg"></head></html>`)
	})
	mux.HandleFunc("/icon.svg", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		_, _ = io.WriteString(w, `<svg xmlns="http://www.w3.org/2000/svg"></svg>`)
	})
	mux.HandleFunc("/big-page", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, `<html><head><link rel="icon" href="/big.png"></head></html>`)
	})
	mux.HandleFunc("/big.png", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{1}, int(iconMaxBytes)+1)...))
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	env.handler.FetchClient = server.Client()

	for _, tc := range []struct{ path, err string }{
		{"/svg-page", "svg_not_allowed"},
		{"/big-page", "icon_too_large"},
	} {
		resp := iconFetchRequest(t, env, 1, server.URL+tc.path)
		if resp.Code != http.StatusBadRequest {
			t.Fatalf("%s: status=%d body=%s", tc.path, resp.Code, resp.Body.String())
		}
		if code, _ := decodeIconBody(t, resp)["error"].(string); code != tc.err {
			t.Fatalf("%s: error code=%q body=%s", tc.path, code, resp.Body.String())
		}
	}
}

func TestIconFetchURLNormalizationAndAddressFilter(t *testing.T) {
	valid := map[string]string{
		"example.com":           "https://example.com",
		"http://nas.local:8080": "http://nas.local:8080",
	}
	for input, want := range valid {
		got, err := parseIconFetchURL(input)
		if err != nil {
			t.Fatalf("parse %q: %v", input, err)
		}
		if got == nil || got.String() != want {
			t.Fatalf("parse %q = %v, want %q", input, got, want)
		}
	}
	if _, err := parseIconFetchURL("http://"); err == nil {
		t.Fatal("accepted empty host")
	}

	blocked := []string{
		"127.0.0.1", "127.8.9.10", "::1", "0.0.0.0", "::", "169.254.169.254",
		"fe80::1", "224.0.0.1", "255.255.255.255", "100.64.0.1", "100.100.100.200",
		"192.0.0.10", "198.18.0.1", "240.0.0.1",
	}
	for _, raw := range blocked {
		ip := parseIPForIconTest(t, raw)
		if !isBlockedIconFetchIP(ip) {
			t.Run(raw, func(t *testing.T) { t.Fatalf("address %s was not blocked", raw) })
		}
	}
	allowed := []string{"10.0.0.5", "172.16.0.5", "192.168.1.10", "8.8.8.8", "fd00::1"}
	for _, raw := range allowed {
		ip := parseIPForIconTest(t, raw)
		if isBlockedIconFetchIP(ip) {
			t.Run(raw, func(t *testing.T) { t.Fatalf("address %s was blocked", raw) })
		}
	}
	if !strings.HasPrefix(iconFetchUserAgent, "Sun-Panel-Next") {
		t.Fatalf("unexpected user agent %q", iconFetchUserAgent)
	}
}
