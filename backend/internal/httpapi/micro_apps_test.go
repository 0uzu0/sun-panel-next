package httpapi

import (
	"archive/zip"
	"mime/multipart"
	"os"
	"path/filepath"
	"testing"
)

func makeMicroAppZip(t *testing.T, files map[string]string) (*os.File, int64) {
	t.Helper()
	file, err := os.CreateTemp(t.TempDir(), "package-*.zip")
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	for name, content := range files {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	info, err := file.Stat()
	if err != nil {
		t.Fatal(err)
	}
	return file, info.Size()
}
func TestMicroAppPackageExtraction(t *testing.T) {
	file, size := makeMicroAppZip(t, map[string]string{
		"manifest.json": `{"key":"hello-world","name":"Hello World","version":"1.0.0","description":"demo","permissions":[]}`,
		"index.html":    "<h1>Hello</h1>",
		"assets/app.js": "console.log('safe')",
	})
	defer file.Close()
	handler := &MicroAppHandler{StorageDir: t.TempDir()}
	manifest, hash, stage, err := handler.extractPackage(file, &multipart.FileHeader{Size: size})
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(stage)
	if manifest.Key != "hello-world" || manifest.Version != "1.0.0" || len(hash) != 64 {
		t.Fatalf("unexpected package metadata: %+v hash=%s", manifest, hash)
	}
	if _, err := os.Stat(filepath.Join(stage, "assets", "app.js")); err != nil {
		t.Fatalf("nested assets should extract: %v", err)
	}
}
func TestMicroAppPackageRejectsTraversal(t *testing.T) {
	file, size := makeMicroAppZip(t, map[string]string{"../escape.js": "alert(1)"})
	defer file.Close()
	handler := &MicroAppHandler{StorageDir: t.TempDir()}
	_, _, _, err := handler.extractPackage(file, &multipart.FileHeader{Size: size})
	if err == nil {
		t.Fatal("path traversal archive must be rejected")
	}
}

func TestMicroAppRequestLimitIncludesBoundedMultipartOverhead(t *testing.T) {
	if microAppRequestLimit != (11 << 20) {
		t.Fatalf("request body limit = %d, want 11 MiB", microAppRequestLimit)
	}
}
