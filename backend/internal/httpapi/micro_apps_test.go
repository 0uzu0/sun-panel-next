package httpapi

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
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

// microAppTestEnv mounts the micro app routes on a bare engine. The production
// session and permission middleware are replaced by a header driven user id so
// the handler behaviour itself is what gets covered.
type microAppTestEnv struct {
	db     *gorm.DB
	dir    string
	engine *gin.Engine
}

func microAppTestAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		uid := uint(1)
		if value, err := strconv.Atoi(c.GetHeader("X-Test-User")); err == nil && value > 0 {
			uid = uint(value)
		}
		c.Set("user_id", uid)
		c.Next()
	}
}

func newMicroAppTestEnv(t *testing.T) *microAppTestEnv {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&database.MicroAppPackage{}, &database.MicroAppInstallation{}, &database.MicroAppData{}, &database.QuickNote{}, &database.Dashboard{}, &database.DashboardGroup{}, &database.DashboardCard{}, &database.DashboardCardAddress{}, &database.NetworkRule{}, &database.SystemSetting{}, &database.AuditEvent{}); err != nil {
		t.Fatal(err)
	}
	if err = db.Create(&database.SystemSetting{Key: "micro_app_upload_enabled", Value: "true"}).Error; err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	handler := &MicroAppHandler{DB: db, StorageDir: dir}
	engine := gin.New()
	engine.Use(microAppTestAuth())
	engine.POST("/api/v1/micro-apps", handler.Upload)
	engine.GET("/api/v1/micro-apps", handler.List)
	engine.GET("/api/v1/micro-apps/:id/content/*filepath", handler.ServeContent)
	engine.GET("/api/v1/micro-apps/sdk.js", handler.SDK)
	engine.GET("/api/v1/micro-apps/:id/data", handler.ListData)
	engine.PUT("/api/v1/micro-apps/:id/data/:key", handler.SetData)
	engine.DELETE("/api/v1/micro-apps/:id/data/:key", handler.DeleteData)
	engine.GET("/api/v1/micro-apps/:id/settings", handler.Settings)
	engine.PUT("/api/v1/micro-apps/:id/settings", handler.UpdateSettings)
	engine.GET("/api/v1/micro-apps/:id/platform/notes", handler.PlatformNotes)
	engine.GET("/api/v1/micro-apps/:id/platform/dashboard", handler.PlatformDashboard)
	engine.POST("/api/v1/micro-apps/:id/network", handler.NetworkProxy)
	return &microAppTestEnv{db: db, dir: dir, engine: engine}
}

// microAppZipBytes builds an in-memory archive so upload tests exercise the
// multipart path exactly like a real client would.
func microAppZipBytes(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for name, content := range files {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = entry.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

// microAppManifestJSON renders a manifest body with the baseline fields applied
// and per-test overrides on top.
func microAppManifestJSON(t *testing.T, fields map[string]any) string {
	t.Helper()
	manifest := map[string]any{"key": "hello-world", "name": "Hello World", "version": "1.0.0", "description": "demo"}
	for key, value := range fields {
		manifest[key] = value
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func microAppPackageFiles(t *testing.T, fields map[string]any) map[string]string {
	t.Helper()
	return map[string]string{
		"manifest.json": microAppManifestJSON(t, fields),
		"index.html":    "<h1>Index</h1>",
	}
}

func (e *microAppTestEnv) upload(t *testing.T, files map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("package", "micro-app.zip")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = part.Write(microAppZipBytes(t, files)); err != nil {
		t.Fatal(err)
	}
	if err = writer.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/v1/micro-apps", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	recorder := httptest.NewRecorder()
	e.engine.ServeHTTP(recorder, request)
	return recorder
}

func (e *microAppTestEnv) get(t *testing.T, target string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, target, nil)
	recorder := httptest.NewRecorder()
	e.engine.ServeHTTP(recorder, request)
	return recorder
}

func decodeMicroAppBody(t *testing.T, recorder *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response %q: %v", recorder.Body.String(), err)
	}
	return payload
}

func requireMicroAppError(t *testing.T, recorder *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if recorder.Code != status {
		t.Fatalf("status = %d, want %d (body %s)", recorder.Code, status, recorder.Body.String())
	}
	if code == "" {
		return
	}
	if got := decodeMicroAppBody(t, recorder)["error"]; got != code {
		t.Fatalf("error = %v, want %s (body %s)", got, code, recorder.Body.String())
	}
}

func TestUploadRejectsUnknownPermission(t *testing.T) {
	env := newMicroAppTestEnv(t)
	files := microAppPackageFiles(t, map[string]any{"permissions": []string{"dashboard.read", "system.write"}})
	requireMicroAppError(t, env.upload(t, files), http.StatusBadRequest, "invalid_micro_app_manifest")
}

func TestUploadRejectsBadSize(t *testing.T) {
	env := newMicroAppTestEnv(t)
	requireMicroAppError(t, env.upload(t, microAppPackageFiles(t, map[string]any{"size": "3x3"})), http.StatusBadRequest, "invalid_micro_app_manifest")
}

func TestUploadRejectsMissingEntry(t *testing.T) {
	env := newMicroAppTestEnv(t)
	requireMicroAppError(t, env.upload(t, microAppPackageFiles(t, map[string]any{"entry": "app/main.html"})), http.StatusBadRequest, "invalid_micro_app_manifest")
}

func TestUploadAcceptsWhitelistedPermissionsAndSize(t *testing.T) {
	env := newMicroAppTestEnv(t)
	files := microAppPackageFiles(t, map[string]any{
		"size":                 "2x2",
		"entry":                "app/main.html",
		"icon":                 "🧩",
		"author":               "Ada Lovelace",
		"homepage":             "https://example.com/hello",
		"permissions":          []string{"notes.read", "notes.write", "dashboard.read", "notes.read"},
		"min_platform_version": "1.0.0",
	})
	files["app/main.html"] = "<h1>Entry</h1>"
	recorder := env.upload(t, files)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body %s)", recorder.Code, recorder.Body.String())
	}
	created, ok := decodeMicroAppBody(t, recorder)["data"].(map[string]any)
	if !ok {
		t.Fatalf("upload response has no data object: %s", recorder.Body.String())
	}
	if created["size"] != "2x2" || created["entry"] != "app/main.html" || created["icon"] != "🧩" ||
		created["author"] != "Ada Lovelace" || created["homepage"] != "https://example.com/hello" {
		t.Fatalf("upload did not echo the declared capabilities: %v", created)
	}
	if permissions, isList := created["permissions"].([]any); !isList || len(permissions) != 3 {
		t.Fatalf("permissions = %v, want 3 deduplicated entries", created["permissions"])
	}
	if _, leaked := created["storage_path"]; leaked {
		t.Fatalf("storage path must not leak: %v", created)
	}

	listed := env.get(t, "/api/v1/micro-apps")
	if listed.Code != http.StatusOK {
		t.Fatalf("list status = %d, want 200 (body %s)", listed.Code, listed.Body.String())
	}
	rows, ok := decodeMicroAppBody(t, listed)["data"].([]any)
	if !ok || len(rows) != 1 {
		t.Fatalf("list data = %v, want exactly one package", listed.Body.String())
	}
	row, ok := rows[0].(map[string]any)
	if !ok {
		t.Fatalf("unexpected list row: %v", rows[0])
	}
	if row["size"] != "2x2" || row["entry"] != "app/main.html" || row["icon"] != "🧩" ||
		row["author"] != "Ada Lovelace" || row["homepage"] != "https://example.com/hello" {
		t.Fatalf("list did not expose the declared capabilities: %v", row)
	}
	if permissions, isList := row["permissions"].([]any); !isList || len(permissions) != 3 {
		t.Fatalf("list permissions = %v, want 3 deduplicated entries", row["permissions"])
	}
	if _, leaked := row["storage_path"]; leaked {
		t.Fatalf("storage path must not leak: %v", row)
	}
}

func TestUploadRejectsOlderPlatformRequirement(t *testing.T) {
	env := newMicroAppTestEnv(t)
	previous := Version
	Version = "1.1.0"
	t.Cleanup(func() { Version = previous })
	requireMicroAppError(t, env.upload(t, microAppPackageFiles(t, map[string]any{"min_platform_version": "1.2.0"})), http.StatusBadRequest, "micro_app_requires_newer_platform")

	// A requirement the running platform already satisfies is accepted.
	accepted := microAppPackageFiles(t, map[string]any{"key": "newer-app", "min_platform_version": "1.1.0"})
	if recorder := env.upload(t, accepted); recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body %s)", recorder.Code, recorder.Body.String())
	}
}

func TestServeContentUsesManifestEntry(t *testing.T) {
	env := newMicroAppTestEnv(t)
	files := microAppPackageFiles(t, map[string]any{"entry": "app/main.html"})
	files["app/main.html"] = "<h1>Entry</h1>"
	recorder := env.upload(t, files)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body %s)", recorder.Code, recorder.Body.String())
	}
	created, ok := decodeMicroAppBody(t, recorder)["data"].(map[string]any)
	if !ok {
		t.Fatalf("upload response has no data object: %s", recorder.Body.String())
	}
	id := uint(created["id"].(float64))
	if err := env.db.Create(&database.MicroAppInstallation{UserID: 1, PackageID: id, Enabled: true}).Error; err != nil {
		t.Fatal(err)
	}
	base := "/api/v1/micro-apps/" + strconv.FormatUint(uint64(id), 10) + "/content/"
	root := env.get(t, base)
	if root.Code != http.StatusOK {
		t.Fatalf("root status = %d, want 200 (body %s)", root.Code, root.Body.String())
	}
	if body := root.Body.String(); body != "<h1>Entry</h1>" {
		t.Fatalf("root body = %q, want the manifest entry", body)
	}
	// index.html still ships in the package and stays reachable by name.
	direct := env.get(t, base+"index.html")
	if direct.Code != http.StatusOK || direct.Body.String() != "<h1>Index</h1>" {
		t.Fatalf("index.html = %d %q, want 200 with the packaged index", direct.Code, direct.Body.String())
	}
}
