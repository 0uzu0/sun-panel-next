package httpapi

import "testing"

func TestValidateTrustedSource(t *testing.T) {
	valid, err := validateTrustedSource("https://github.com/example/apps")
	if err != nil || valid != "https://github.com/example/apps" {
		t.Fatalf("valid HTTPS source rejected: %q %v", valid, err)
	}
	for _, value := range []string{"http://example.com/feed", "https://localhost/feed", "https://127.0.0.1/feed", "https://10.0.0.5/feed", "https://user:pass@example.com/feed", "https://example.com:8443/feed", "https://example.com/feed?token=secret"} {
		if _, err := validateTrustedSource(value); err == nil {
			t.Fatalf("unsafe source accepted: %s", value)
		}
	}
}
