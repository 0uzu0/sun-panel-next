package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"github.com/gin-gonic/gin"
)

func TestPublicDashboardDisabledByDefault(t *testing.T) {
	db := platformTestDB(t)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/public", (&PublicDashboardHandler{DB: db}).Get)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/public", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("public access should default off, got %d", rec.Code)
	}
}
func TestPublicDashboardOnlyReturnsExplicitPublicLinks(t *testing.T) {
	db := platformTestDB(t)
	db.Model(&database.SystemSetting{}).Where("key=?", "public_access_enabled").Update("value", "true")
	group := database.DashboardGroup{DashboardID: 1, UserID: 1, Title: "Public"}
	if err := db.Create(&group).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&database.DashboardCard{GroupID: group.ID, UserID: 1, Title: "Public link", URL: "https://example.com", IsPublic: true}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&database.DashboardCard{GroupID: group.ID, UserID: 1, Title: "Private secret", URL: "https://private.example", IsPublic: false}).Error; err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/public", (&PublicDashboardHandler{DB: db}).Get)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/public", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Public link") || strings.Contains(rec.Body.String(), "Private secret") {
		t.Fatalf("unexpected public output: %d %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Data struct {
			Groups []struct {
				Cards []map[string]any `json:"cards"`
			} `json:"groups"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Data.Groups) != 1 || len(payload.Data.Groups[0].Cards) != 1 {
		t.Fatalf("expected only one public card: %+v", payload)
	}
}
