package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func platformTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(db); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestPlatformDefaultsAndAppRegistry(t *testing.T) {
	db := platformTestDB(t)
	var public database.SystemSetting
	if err := db.First(&public, "key = ?", "public_access_enabled").Error; err != nil {
		t.Fatal(err)
	}
	if public.Value != "false" {
		t.Fatalf("public access must default off, got %q", public.Value)
	}
	var docker database.SystemSetting
	if err := db.First(&docker, "key = ?", "docker_integration_enabled").Error; err != nil {
		t.Fatal(err)
	}
	if docker.Value != "false" {
		t.Fatalf("Docker integration must default off, got %q", docker.Value)
	}

	h := &AppHandler{DB: db}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/apps", func(c *gin.Context) { c.Set("user_id", uint(5)); h.List(c) })
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/apps", nil))
	if w.Code != 200 {
		t.Fatalf("expected app registry, got %d: %s", w.Code, w.Body.String())
	}
}

func TestRequirePermission(t *testing.T) {
	db := platformTestDB(t)
	var admin database.Role
	if err := db.First(&admin, "code = ?", "admin").Error; err != nil {
		t.Fatal(err)
	}
	var permission database.Permission
	if err := db.First(&permission, "code = ?", "system.read").Error; err != nil {
		t.Fatal(err)
	}
	user := database.User{Email: "admin@example.test", DisplayName: "Admin", PasswordHash: "unused", Status: "active"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&database.UserRole{UserID: user.ID, RoleID: admin.ID}).Error; err != nil {
		t.Fatal(err)
	}

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/protected", func(c *gin.Context) { c.Set("user_id", user.ID); c.Next() }, RequirePermission(db, "system.read"), func(c *gin.Context) { c.Status(204) })
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/protected", nil))
	if w.Code != 204 {
		t.Fatalf("admin permission should pass, got %d", w.Code)
	}

	other := database.User{Email: "user@example.test", DisplayName: "User", PasswordHash: "unused", Status: "active"}
	if err := db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	w = httptest.NewRecorder()
	r2 := gin.New()
	r2.GET("/protected", func(c *gin.Context) { c.Set("user_id", other.ID); c.Next() }, RequirePermission(db, "system.read"), func(c *gin.Context) { c.Status(204) })
	r2.ServeHTTP(w, httptest.NewRequest("GET", "/protected", nil))
	if w.Code != 403 {
		t.Fatalf("user without permission should be denied, got %d", w.Code)
	}
}

func TestStandardUserRoleHasDashboardPermissions(t *testing.T) {
	db := platformTestDB(t)
	var role database.Role
	if err := db.Where("code = ?", "user").First(&role).Error; err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"dashboard.read", "dashboard.write"} {
		var count int64
		if err := db.Table("role_permissions").Joins("JOIN permissions ON permissions.id = role_permissions.permission_id").
			Where("role_permissions.role_id = ? AND permissions.code = ?", role.ID, code).Count(&count).Error; err != nil {
			t.Fatal(err)
		}
		if count != 1 {
			t.Fatalf("standard user role must include %s", code)
		}
	}
}

func TestUpdateSettingWritesKnownKeysOnly(t *testing.T) {
	db := platformTestDB(t)
	gin.SetMode(gin.TestMode)
	h := &AppHandler{DB: db}
	r := gin.New()
	r.PUT("/settings/:key", func(c *gin.Context) { c.Set("user_id", uint(1)); h.UpdateSetting(c) })

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/settings/public_access_enabled", strings.NewReader(`{"value":true}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("known setting must update, got %d %s", rec.Code, rec.Body.String())
	}
	var stored database.SystemSetting
	if err := db.First(&stored, "`key` = ?", "public_access_enabled").Error; err != nil {
		t.Fatal(err)
	}
	if stored.Value != "true" {
		t.Fatalf("setting value was not persisted, got %q", stored.Value)
	}
	if !strings.Contains(rec.Body.String(), `"value":"true"`) {
		t.Fatalf("response must echo the stored value, got %s", rec.Body.String())
	}

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/settings/unknown_setting", strings.NewReader(`{"value":true}`)))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown setting must stay 404, got %d %s", rec.Code, rec.Body.String())
	}
	var created int64
	db.Model(&database.SystemSetting{}).Where("`key` = ?", "unknown_setting").Count(&created)
	if created != 0 {
		t.Fatal("unknown settings must not be created")
	}
}
