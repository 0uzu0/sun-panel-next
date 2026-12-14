package config

import "testing"

func TestLoadSetsAndValidatesAppBaseURL(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	t.Setenv("BOOTSTRAP_TOKEN", "test-bootstrap-token-0123456789abcdef")
	t.Setenv("APP_BASE_URL", "https://panel.example.com")
	t.Setenv("APP_PORT", "3002")
	t.Setenv("COOKIE_SECURE", "true")
	t.Setenv("COOKIE_SAME_SITE", "strict")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AppBaseURL != "https://panel.example.com" || !cfg.CookieSecure {
		t.Fatalf("unexpected config: %+v", cfg)
	}
	t.Setenv("APP_BASE_URL", "https://user:secret@example.com/path")
	if _, err := Load(); err == nil {
		t.Fatal("invalid base URL must be rejected")
	}
}
func TestLoadRejectsInvalidPortAndCookiePolicy(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	t.Setenv("BOOTSTRAP_TOKEN", "0123456789abcdef0123456789abcdef")
	t.Setenv("APP_PORT", "70000")
	if _, err := Load(); err == nil {
		t.Fatal("out-of-range port must fail")
	}
	t.Setenv("APP_PORT", "3002")
	t.Setenv("COOKIE_SECURE", "false")
	t.Setenv("COOKIE_SAME_SITE", "none")
	if _, err := Load(); err == nil {
		t.Fatal("SameSite=None requires Secure cookie")
	}
}
func TestTrustedProxyParsing(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	t.Setenv("BOOTSTRAP_TOKEN", "0123456789abcdef0123456789abcdef")
	t.Setenv("TRUSTED_PROXIES", "127.0.0.1,10.10.0.0/16")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.TrustedProxies) != 2 || cfg.TrustedProxies[0] != "127.0.0.1/32" || cfg.TrustedProxies[1] != "10.10.0.0/16" {
		t.Fatalf("unexpected trusted proxies: %v", cfg.TrustedProxies)
	}
	t.Setenv("TRUSTED_PROXIES", "all")
	if _, err := Load(); err == nil {
		t.Fatal("invalid trusted proxy input must fail")
	}
}

func TestLoadRejectsWeakBootstrapTokenOutsideTest(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("BOOTSTRAP_TOKEN", "short")
	if _, err := Load(); err == nil {
		t.Fatal("production must reject a short bootstrap token")
	}
	t.Setenv("BOOTSTRAP_TOKEN", "0123456789abcdef0123456789abcdef")
	if _, err := Load(); err != nil {
		t.Fatalf("32-byte bootstrap token should be accepted: %v", err)
	}
}
