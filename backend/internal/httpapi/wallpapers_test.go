package httpapi

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"github.com/gin-gonic/gin"
)

func TestWallpaperUploadLifecycle(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &WallpaperHandler{StorageDir: t.TempDir()}
	router := gin.New()
	router.POST("/wallpapers", h.Upload)
	router.GET("/wallpapers", h.List)
	router.DELETE("/wallpapers/:name", h.Delete)
	router.GET("/api/v1/uploads/wallpapers/:name", h.Serve)

	png := append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{0}, 64)...)
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, err := writer.CreateFormFile("file", "bg.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(png); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/wallpapers", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload failed: %d %s", rec.Code, rec.Body.String())
	}
	var uploaded wallpaperItem
	if err := json.Unmarshal(rec.Body.Bytes(), &uploaded); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(uploaded.URL, wallpaperURLPrefix) || uploaded.Size != int64(len(png)) {
		t.Fatalf("unexpected upload response: %+v", uploaded)
	}

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/wallpapers", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), uploaded.Name) {
		t.Fatalf("list failed: %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, uploaded.URL, nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("serve failed: %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/wallpapers/"+uploaded.Name, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("delete failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, uploaded.URL, nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("deleted wallpaper must be gone, got %d", rec.Code)
	}
}

func TestWallpaperUploadRejectsNonRaster(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &WallpaperHandler{StorageDir: t.TempDir()}
	router := gin.New()
	router.POST("/wallpapers", h.Upload)

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, _ := writer.CreateFormFile("file", "x.txt")
	_, _ = part.Write([]byte("not an image"))
	_ = writer.Close()
	req := httptest.NewRequest(http.MethodPost, "/wallpapers", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "unsupported_wallpaper_type") {
		t.Fatalf("non-raster must be rejected, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestAdminSettingsKeepStringAndBoolTypes(t *testing.T) {
	db := platformTestDB(t)
	gin.SetMode(gin.TestMode)
	if err := db.Create(&database.SystemSetting{Key: "site_title", Value: "我的导航"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&database.SystemSetting{}).Where("`key` = ?", "public_access_enabled").Update("value", "true").Error; err != nil {
		t.Fatal(err)
	}
	h := &AppHandler{DB: db}
	router := gin.New()
	router.GET("/settings", h.Settings)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/settings", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("settings failed: %d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Data["site_title"] != "我的导航" {
		t.Fatalf("site_title must stay a string, got %#v", out.Data["site_title"])
	}
	if out.Data["public_access_enabled"] != true {
		t.Fatalf("public_access_enabled must be a bool, got %#v", out.Data["public_access_enabled"])
	}
}

func TestAppearanceSettingValidation(t *testing.T) {
	valid := map[string]json.RawMessage{
		"wallpaper_scrim": json.RawMessage(`"80"`),
		"site_logo_url":   json.RawMessage(`"/api/v1/uploads/icons/` + strings.Repeat("a", 64) + `.png"`),
		"wallpaper_url":   json.RawMessage(`"/api/v1/uploads/wallpapers/` + strings.Repeat("a", 64) + `.png"`),
	}
	for key, raw := range valid {
		if _, code := normalizeSettingValue(key, raw); code != "" {
			t.Fatalf("%s should accept %s, got %s", key, raw, code)
		}
	}
	invalid := map[string]json.RawMessage{
		"wallpaper_scrim": json.RawMessage(`"81"`),
		"site_logo_url":   json.RawMessage(`"javascript:alert(1)"`),
		"wallpaper_url":   json.RawMessage(`"/etc/passwd"`),
	}
	for key, raw := range invalid {
		if _, code := normalizeSettingValue(key, raw); code != "invalid_setting_value" {
			t.Fatalf("%s should reject %s, got %q", key, raw, code)
		}
	}
}
