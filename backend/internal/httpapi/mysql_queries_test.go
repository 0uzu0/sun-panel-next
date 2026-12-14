package httpapi

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	nativeMySQL "github.com/go-sql-driver/mysql"

	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"github.com/gin-gonic/gin"
	mysqlDriver "gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestMySQLSystemSettingAndCatalogQueries(t *testing.T) {
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("TEST_MYSQL_DSN is not configured")
	}
	parsed, err := nativeMySQL.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	serverConfig := *parsed
	serverConfig.DBName = ""
	serverDB, err := gorm.Open(mysqlDriver.Open(serverConfig.FormatDSN()), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	serverSQL, err := serverDB.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer serverSQL.Close()
	if err := serverDB.Exec("CREATE DATABASE IF NOT EXISTS sun_panel_next_http_test CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci").Error; err != nil {
		t.Fatal(err)
	}
	testConfig := *parsed
	testConfig.DBName = "sun_panel_next_http_test"
	db, err := gorm.Open(mysqlDriver.Open(testConfig.FormatDSN()), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	if err := database.Migrate(db); err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/settings", (&AppHandler{DB: db}).Settings)
	router.GET("/micro-apps", (&MicroAppHandler{DB: db}).AdminList)
	router.GET("/public", (&PublicDashboardHandler{DB: db}).Get)
	for _, path := range []string{"/settings", "/micro-apps", "/public"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if path == "/public" && rec.Code != http.StatusNotFound {
			t.Fatalf("public should be off by default, got %d", rec.Code)
		}
		if path != "/public" && rec.Code != http.StatusOK {
			t.Fatalf("%s query failed: %d %s", path, rec.Code, rec.Body.String())
		}
	}
}
