package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"github.com/gin-gonic/gin"
)

func TestPublicRateLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/public", PublicRateLimit(2, time.Minute), func(c *gin.Context) { c.Status(http.StatusNoContent) })
	for i := 0; i < 2; i++ {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/public", nil))
		if rec.Code != http.StatusNoContent {
			t.Fatalf("request %d should pass, got %d", i+1, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/public", nil))
	if rec.Code != http.StatusTooManyRequests || !strings.Contains(rec.Body.String(), "rate_limited") {
		t.Fatalf("third request should be rate limited with rate_limited, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestListUsersPagination(t *testing.T) {
	db := platformTestDB(t)
	for i := 1; i <= 5; i++ {
		if err := db.Create(&database.User{Email: fmt.Sprintf("u%d@example.test", i), DisplayName: fmt.Sprintf("U%d", i), PasswordHash: "hash", Status: "active"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	h := &UserManagementHandler{DB: db}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/users", h.ListUsers)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/users?page=2&per_page=2", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("list users failed: %d %s", rec.Code, rec.Body.String())
	}
	var page struct {
		Data    []gin.H `json:"data"`
		Total   int64   `json:"total"`
		Page    int     `json:"page"`
		PerPage int     `json:"per_page"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if page.Total != 5 || page.Page != 2 || page.PerPage != 2 || len(page.Data) != 2 {
		t.Fatalf("unexpected page: %+v", page)
	}
	if page.Data[0]["email"] != "u3@example.test" || page.Data[1]["email"] != "u4@example.test" {
		t.Fatalf("unexpected page contents: %+v", page.Data)
	}
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/users?page=0", nil))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "invalid_pagination") {
		t.Fatalf("invalid page should be rejected, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestQuickNotesPagination(t *testing.T) {
	db := platformTestDB(t)
	for i := 1; i <= 3; i++ {
		if err := db.Create(&database.QuickNote{UserID: 7, Title: fmt.Sprintf("N%d", i), Content: "body"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	notes := &QuickNotesHandler{DB: db}
	router.GET("/notes", func(c *gin.Context) { c.Set("user_id", uint(7)); notes.List(c) })
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/notes?page=2&per_page=2", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("list notes failed: %d %s", rec.Code, rec.Body.String())
	}
	var page struct {
		Data    []database.QuickNote `json:"data"`
		Total   int64                `json:"total"`
		PerPage int                  `json:"per_page"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if page.Total != 3 || len(page.Data) != 1 || page.PerPage != 2 {
		t.Fatalf("unexpected page: %+v", page)
	}
}

func TestAuditFailureFailsTheRequest(t *testing.T) {
	db := platformTestDB(t)
	if err := db.Migrator().DropTable(&database.AuditEvent{}); err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	h := &UserManagementHandler{DB: db}
	router.POST("/users", func(c *gin.Context) { c.Set("user_id", uint(1)); h.CreateUser(c) })
	body := `{"email":"audit@example.test","display_name":"Audit","password":"long-password-123","role_code":"user"}`
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/users", strings.NewReader(body)))
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "audit_failed") {
		t.Fatalf("audit failure must fail the request, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestWallpaperSettings(t *testing.T) {
	db := platformTestDB(t)
	gin.SetMode(gin.TestMode)
	h := &AppHandler{DB: db}
	router := gin.New()
	router.PUT("/settings/:key", func(c *gin.Context) { c.Set("user_id", uint(1)); h.UpdateSetting(c) })
	router.GET("/settings", h.PublicSettings)

	put := func(path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, path, strings.NewReader(body)))
		return rec
	}
	if rec := put("/settings/wallpaper_type", `{"value":"image"}`); rec.Code != http.StatusOK {
		t.Fatalf("set wallpaper_type failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := put("/settings/wallpaper_url", `{"value":"https://example.test/wall.jpg"}`); rec.Code != http.StatusOK {
		t.Fatalf("set wallpaper_url failed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := put("/settings/wallpaper_type", `{"value":"video"}`); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "invalid_setting_value") {
		t.Fatalf("video wallpaper must be rejected, got %d %s", rec.Code, rec.Body.String())
	}
	if rec := put("/settings/wallpaper_url", `{"value":"javascript:alert(1)"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("unsafe wallpaper URL must be rejected, got %d %s", rec.Code, rec.Body.String())
	}
	if rec := put("/settings/wallpaper_url", `{"value":"aurora"}`); rec.Code != http.StatusOK {
		t.Fatalf("gradient preset should be accepted, got %d %s", rec.Code, rec.Body.String())
	}
	if rec := put("/settings/site_title", `{"value":"  我的导航  "}`); rec.Code != http.StatusOK {
		t.Fatalf("set site_title failed: %d %s", rec.Code, rec.Body.String())
	}
	tooLong := fmt.Sprintf(`{"value":"%s"}`, strings.Repeat("a", 41))
	if rec := put("/settings/site_title", tooLong); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "invalid_setting_value") {
		t.Fatalf("too long site_title must be rejected, got %d %s", rec.Code, rec.Body.String())
	}

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/settings", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("public settings failed: %d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Data map[string]string `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Data["wallpaper_type"] != "image" || out.Data["wallpaper_url"] != "aurora" {
		t.Fatalf("unexpected appearance settings: %+v", out.Data)
	}
	if out.Data["site_title"] != "我的导航" {
		t.Fatalf("unexpected site title: %+v", out.Data)
	}
}

func TestNormalizeSettingValueKeepsBooleanContract(t *testing.T) {
	db := platformTestDB(t)
	h := &AppHandler{DB: db}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.PUT("/settings/:key", func(c *gin.Context) { c.Set("user_id", uint(1)); h.UpdateSetting(c) })
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/settings/public_access_enabled", strings.NewReader(`{"value":true}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("boolean setting failed: %d %s", rec.Code, rec.Body.String())
	}
	var setting database.SystemSetting
	if err := db.First(&setting, "`key` = ?", "public_access_enabled").Error; err != nil {
		t.Fatal(err)
	}
	if setting.Value != "true" {
		t.Fatalf("expected true, got %q", setting.Value)
	}
	if _, code := normalizeSettingValue("public_access_enabled", json.RawMessage(`"yes"`)); code != "invalid_request" {
		t.Fatalf("string for boolean setting must be rejected, got %q", code)
	}
	if _, code := normalizeSettingValue("unknown_key", json.RawMessage(`true`)); code != "setting_not_found" {
		t.Fatalf("unknown key must be rejected, got %q", code)
	}
}

func TestSecurityHeadersAllowHttpsImages(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(SecurityHeaders(false))
	router.GET("/", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "img-src 'self' data: https:") {
		t.Fatalf("CSP must allow https images for iconify icons and wallpapers: %s", csp)
	}
}
