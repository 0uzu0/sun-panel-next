package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"github.com/0uzu0/sun-panel-next/backend/internal/security"
)

func TestCreateUserHashesPasswordAndAssignsRole(t *testing.T) {
	db:=platformTestDB(t)
	var adminRole database.Role
	if err:=db.Where("code=?","admin").First(&adminRole).Error;err!=nil{t.Fatal(err)}
	admin:=database.User{Email:"root@example.test",DisplayName:"Root",PasswordHash:"hash",Status:"active"}
	if err:=db.Create(&admin).Error;err!=nil{t.Fatal(err)}
	if err:=db.Create(&database.UserRole{UserID:admin.ID,RoleID:adminRole.ID}).Error;err!=nil{t.Fatal(err)}
	gin.SetMode(gin.TestMode);r:=gin.New()
	h:=&UserManagementHandler{DB:db}
	r.POST("/users",func(c *gin.Context){c.Set("user_id",admin.ID);h.CreateUser(c)})
	body:=`{"email":"new@example.test","display_name":"New User","password":"long-password-123","role_code":"user"}`
	rec:=httptest.NewRecorder();r.ServeHTTP(rec,httptest.NewRequest(http.MethodPost,"/users",strings.NewReader(body)))
	if rec.Code!=http.StatusCreated{t.Fatalf("create user failed: %d %s",rec.Code,rec.Body.String())}
	var created database.User
	if err:=db.Where("email=?","new@example.test").First(&created).Error;err!=nil{t.Fatal(err)}
	if created.PasswordHash=="long-password-123"||!security.VerifyPassword(created.PasswordHash,"long-password-123"){t.Fatal("password was not safely hashed")}
	var assigned int64
	db.Table("user_roles").Joins("JOIN roles ON roles.id=user_roles.role_id").Where("user_roles.user_id=? AND roles.code='user'",created.ID).Count(&assigned)
	if assigned!=1{t.Fatal("default user role was not assigned")}
}

func TestCannotDisableLastActiveAdmin(t *testing.T) {
	db:=platformTestDB(t)
	var adminRole database.Role
	if err:=db.Where("code=?","admin").First(&adminRole).Error;err!=nil{t.Fatal(err)}
	admin:=database.User{Email:"only-admin@example.test",DisplayName:"Only Admin",PasswordHash:"hash",Status:"active"}
	if err:=db.Create(&admin).Error;err!=nil{t.Fatal(err)}
	if err:=db.Create(&database.UserRole{UserID:admin.ID,RoleID:adminRole.ID}).Error;err!=nil{t.Fatal(err)}
	gin.SetMode(gin.TestMode);r:=gin.New();h:=&UserManagementHandler{DB:db}
	r.PATCH("/users/:id/status",func(c *gin.Context){c.Set("user_id",999);h.UpdateUserStatus(c)})
	rec:=httptest.NewRecorder();r.ServeHTTP(rec,httptest.NewRequest(http.MethodPatch,"/users/1/status",strings.NewReader(`{"status":"disabled"}`)))
	if rec.Code!=http.StatusConflict{t.Fatalf("last active admin must be protected, got %d %s",rec.Code,rec.Body.String())}
	var unchanged database.User
	if err:=db.First(&unchanged,admin.ID).Error;err!=nil{t.Fatal(err)}
	if unchanged.Status!="active"{t.Fatal("last admin was disabled")}
}

func TestAdminCanRevokeUserSession(t *testing.T) {
	db:=platformTestDB(t)
	user:=database.User{Email:"session@example.test",DisplayName:"Session",PasswordHash:"hash",Status:"active"}
	if err:=db.Create(&user).Error;err!=nil{t.Fatal(err)}
	session:=database.UserSession{UserID:user.ID,TokenHash:"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",ExpiresAt:time.Now().Add(time.Hour)}
	if err:=db.Create(&session).Error;err!=nil{t.Fatal(err)}
	gin.SetMode(gin.TestMode);r:=gin.New();h:=&UserManagementHandler{DB:db}
	r.DELETE("/sessions/:id",func(c *gin.Context){c.Set("user_id",1);h.RevokeSession(c)})
	rec:=httptest.NewRecorder();r.ServeHTTP(rec,httptest.NewRequest(http.MethodDelete,"/sessions/1",nil))
	if rec.Code!=http.StatusNoContent{t.Fatalf("revoke session failed: %d %s",rec.Code,rec.Body.String())}
	var revoked database.UserSession
	if err:=db.First(&revoked,session.ID).Error;err!=nil{t.Fatal(err)}
	if revoked.RevokedAt==nil{t.Fatal("session was not revoked")}
}

func TestCannotRemoveLastAdminThroughCustomRolePermissions(t *testing.T) {
	db := platformTestDB(t)
	var adminRole database.Role
	if err := db.Where("code = ?", "admin").First(&adminRole).Error; err != nil { t.Fatal(err) }
	var admin database.User
	if err := db.First(&admin).Error; err == nil { t.Fatal("expected an empty identity database") }
	admin = database.User{Email:"custom-admin@example.test", DisplayName:"Custom Admin", PasswordHash:"hash", Status:"active"}
	if err := db.Create(&admin).Error; err != nil { t.Fatal(err) }
	var permission database.Permission
	if err := db.Where("code = ?", "system.admin").First(&permission).Error; err != nil { t.Fatal(err) }
	custom := database.Role{Code:"custom-admin", Name:"Custom Admin"}
	if err := db.Create(&custom).Error; err != nil { t.Fatal(err) }
	if err := db.Create(&database.RolePermission{RoleID:custom.ID, PermissionID:permission.ID}).Error; err != nil { t.Fatal(err) }
	if err := db.Create(&database.UserRole{UserID:admin.ID, RoleID:custom.ID}).Error; err != nil { t.Fatal(err) }
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := &UserManagementHandler{DB:db}
	r.PUT("/roles/:id/permissions", func(c *gin.Context) { c.Set("user_id", admin.ID); h.UpdateRolePermissions(c) })
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/roles/"+strconv.FormatUint(uint64(custom.ID), 10)+"/permissions", strings.NewReader(`{"permissions":["dashboard.read"]}`)))
	if rec.Code != http.StatusConflict { t.Fatalf("removing final effective admin permission must fail, got %d %s", rec.Code, rec.Body.String()) }
	var remaining int64
	db.Model(&database.RolePermission{}).Where("role_id = ? AND permission_id = ?", custom.ID, permission.ID).Count(&remaining)
	if remaining != 1 { t.Fatal("failed permission update must roll back") }
}
