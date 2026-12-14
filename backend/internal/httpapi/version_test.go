package httpapi

import "testing"

func TestHealthResponseReportsVersion(t *testing.T) {
	original := Version
	t.Cleanup(func() { Version = original })

	Version = "1.2.3"
	body := healthResponse()
	if got, _ := body["version"].(string); got != "1.2.3" {
		t.Fatalf("version = %q, want %q", got, "1.2.3")
	}
	if body["status"] != "ok" || body["service"] != "sun-panel-next" {
		t.Fatalf("unexpected health payload: %#v", body)
	}
}

func TestVersionHasDefault(t *testing.T) {
	if Version == "" {
		t.Fatal("Version must never be empty; /api/v1/health reports it")
	}
}
