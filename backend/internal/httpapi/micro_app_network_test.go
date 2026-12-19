package httpapi

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestMicroAppNetworkManifestValidation(t *testing.T) {
	env := newMicroAppTestEnv(t)
	cases := []struct {
		name   string
		fields map[string]any
	}{
		{"domains without network permission", map[string]any{"network_domains": []string{"api.example.com"}}},
		{"url instead of host", map[string]any{"permissions": []string{"network"}, "network_domains": []string{"https://api.example.com"}}},
		{"bad port", map[string]any{"permissions": []string{"network"}, "network_domains": []string{"api.example.com:notaport"}}},
		{"too many domains", func() map[string]any {
			domains := make([]string, 0, 21)
			for i := 0; i < 21; i++ {
				domains = append(domains, "host"+strconv.Itoa(i)+".example.com")
			}
			return map[string]any{"permissions": []string{"network"}, "network_domains": domains}
		}()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			requireMicroAppError(t, env.upload(t, microAppPackageFiles(t, tc.fields)), http.StatusBadRequest, "invalid_micro_app_manifest")
		})
	}

	id := env.uploadPackage(t, map[string]any{
		"key":             "net-app",
		"permissions":     []string{"network", "micro_app.storage"},
		"network_domains": []string{"api.example.com", "API.example.com", "*.example.com", "example.com:8443"},
	})
	listed := env.get(t, "/api/v1/micro-apps")
	row := decodeMicroAppBody(t, listed)["data"].([]any)[0].(map[string]any)
	domains := row["network_domains"].([]any)
	if len(domains) != 3 || domains[0] != "api.example.com" || domains[1] != "*.example.com" || domains[2] != "example.com:8443" {
		t.Fatalf("network_domains = %v, want lowercased deduplicated list", domains)
	}
	_ = id
}

func TestMicroAppNetworkProxyDenials(t *testing.T) {
	env := newMicroAppTestEnv(t)
	plain := env.uploadPackage(t, map[string]any{"key": "no-net"})
	env.install(t, plain, 1)
	// The package never declared the network capability.
	requireMicroAppError(t, env.do(t, http.MethodPost, microAppURL(plain, "/network"), `{"url":"https://api.example.com"}`, 1), http.StatusForbidden, "micro_app_permission_denied")

	netID := env.uploadPackage(t, map[string]any{
		"key":             "net-deny",
		"permissions":     []string{"network"},
		"network_domains": []string{"api.example.com"},
	})
	env.install(t, netID, 1)
	requireMicroAppError(t, env.do(t, http.MethodPost, microAppURL(netID, "/network"), `{"url":"https://other.example.com/v1"}`, 1), http.StatusForbidden, "micro_app_network_domain_denied")
	requireMicroAppError(t, env.do(t, http.MethodPost, microAppURL(netID, "/network"), `{"url":"ftp://api.example.com"}`, 1), http.StatusBadRequest, "micro_app_network_domain_denied")
	requireMicroAppError(t, env.do(t, http.MethodPost, microAppURL(netID, "/network"), `{"url":""}`, 1), http.StatusBadRequest, "invalid_request")
	requireMicroAppError(t, env.do(t, http.MethodPost, microAppURL(netID, "/network"), `{"url":"https://api.example.com","method":"TRACE"}`, 1), http.StatusBadRequest, "invalid_request")
	// Uninstalled packages are refused before the allowlist is even checked.
	requireMicroAppError(t, env.do(t, http.MethodPost, microAppURL(netID, "/network"), `{"url":"https://api.example.com"}`, 7), http.StatusForbidden, "micro_app_not_installed")
}

func TestMicroAppNetworkProxyForwardsAndReturns(t *testing.T) {
	var seenMethod, seenKey, seenBody, seenCookie string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenMethod = r.Method
		seenKey = r.Header.Get("X-Key")
		seenCookie = r.Header.Get("Cookie")
		body, _ := io.ReadAll(r.Body)
		seenBody = string(body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true,"city":"hangzhou"}`))
	}))
	defer server.Close()
	t.Cleanup(func() { microAppNewNetworkClient = microAppNetworkClient })
	microAppNewNetworkClient = func() *http.Client { return server.Client() }

	env := newMicroAppTestEnv(t)
	id := env.uploadPackage(t, map[string]any{
		"key":             "net-ok",
		"permissions":     []string{"network"},
		"network_domains": []string{"127.0.0.1:" + strconv.Itoa(serverPort(server))},
	})
	env.install(t, id, 1)
	recorder := env.do(t, http.MethodPost, microAppURL(id, "/network"),
		`{"url":"`+server.URL+`/weather?city=hangzhou","method":"POST","headers":{"X-Key":"secret","Cookie":"session=1"},"body":"{\"a\":1}"}`, 1)
	if recorder.Code != http.StatusOK {
		t.Fatalf("proxy status = %d (body %s)", recorder.Code, recorder.Body.String())
	}
	var payload struct {
		Data struct {
			Status  int               `json:"status"`
			Headers map[string]string `json:"headers"`
			Body    string            `json:"body"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Data.Status != http.StatusOK || payload.Data.Headers["Content-Type"] != "application/json" {
		t.Fatalf("unexpected result: %+v", payload.Data)
	}
	decoded, err := base64.StdEncoding.DecodeString(payload.Data.Body)
	if err != nil || string(decoded) != `{"ok":true,"city":"hangzhou"}` {
		t.Fatalf("decoded body = %q err=%v", decoded, err)
	}
	if seenMethod != http.MethodPost || seenKey != "secret" || seenBody != `{"a":1}` {
		t.Fatalf("forwarded request: method=%s x-key=%q body=%q", seenMethod, seenKey, seenBody)
	}
	if seenCookie != "" {
		t.Fatalf("cookie header must not travel to the proxy target, got %q", seenCookie)
	}
}

// helpers kept tiny so the test file stays readable
func serverPort(server *httptest.Server) int {
	// server.URL looks like http://127.0.0.1:port
	port := ""
	for i := len(server.URL) - 1; i >= 0; i-- {
		if server.URL[i] == ':' {
			port = server.URL[i+1:]
			break
		}
	}
	value, err := strconv.Atoi(port)
	if err != nil {
		return 0
	}
	return value
}
