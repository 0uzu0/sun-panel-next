package httpapi

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	mysqlDriver "gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestMySQLSystemSettingAndCatalogQueries(t *testing.T) {
	dsn:=os.Getenv("TEST_MYSQL_DSN");if dsn==""{t.Skip("TEST_MYSQL_DSN is not configured")}
	db,err:=gorm.Open(mysqlDriver.Open(dsn),&gorm.Config{});if err!=nil{t.Fatal(err)}
	sqlDB,err:=db.DB();if err!=nil{t.Fatal(err)};defer sqlDB.Close()
	if err:=database.Migrate(db);err!=nil{t.Fatal(err)}
	gin.SetMode(gin.TestMode)
	router:=gin.New()
	router.GET("/settings",(&AppHandler{DB:db}).Settings)
	router.GET("/micro-apps",(&MicroAppHandler{DB:db}).AdminList)
	router.GET("/public",(&PublicDashboardHandler{DB:db}).Get)
	for _,path:=range []string{"/settings","/micro-apps","/public"}{
		rec:=httptest.NewRecorder();router.ServeHTTP(rec,httptest.NewRequest(http.MethodGet,path,nil))
		if path=="/public"&&rec.Code!=http.StatusNotFound{t.Fatalf("public should be off by default, got %d",rec.Code)}
		if path!="/public"&&rec.Code!=http.StatusOK{t.Fatalf("%s query failed: %d %s",path,rec.Code,rec.Body.String())}
	}
}
