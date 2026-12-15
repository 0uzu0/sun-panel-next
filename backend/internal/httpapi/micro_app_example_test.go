package httpapi

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestHelloCounterExampleManifest keeps the uploadable example under
// examples/hello-counter in sync with the manifest rules the server enforces.
func TestHelloCounterExampleManifest(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "examples", "hello-counter")
	raw, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest microAppManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatalf("decode example manifest: %v", err)
	}
	manifest, code := normalizeMicroAppManifest(manifest, func(entry string) bool {
		_, err := os.Stat(filepath.Join(dir, filepath.FromSlash(entry)))
		return err == nil
	})
	if code != "" {
		t.Fatalf("example manifest rejected: %s", code)
	}
	if manifest.ManifestVersion != 2 || manifest.Key != "hello-counter" || manifest.Size != "2x1" {
		t.Fatalf("unexpected normalized manifest: %+v", manifest)
	}
	if len(manifest.Forms) != 1 || manifest.Forms[0] != "widget" {
		t.Fatalf("forms = %v, want [widget]", manifest.Forms)
	}
	if len(manifest.Settings) != 2 || manifest.Settings[1].Type != "select" {
		t.Fatalf("settings = %+v", manifest.Settings)
	}
	for _, permission := range manifest.Permissions {
		if permission != "micro_app.storage" {
			t.Fatalf("unexpected permission %q", permission)
		}
	}
	index, err := os.ReadFile(filepath.Join(dir, manifest.Entry))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(index), `/api/v1/micro-apps/sdk.js`) {
		t.Fatal("example entry must load the host SDK from an absolute URL")
	}
}
