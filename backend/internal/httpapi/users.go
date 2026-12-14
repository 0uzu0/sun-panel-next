package httpapi

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"github.com/0uzu0/sun-panel-next/backend/internal/security"
	"gorm.io/gorm"
)

type UserManagementHandler struct { DB *gorm.DB }

var roleCodePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,63}$`)

type createUserInput struct {
	Email string `json:"email" binding:"required,email,max=254"`
	DisplayName string `json:"display_name" binding:"required,min=1,max=100"`
	Password string `json:"password" binding:"required,min=12,max=128"`
	RoleCode string `json:"role_code"`
}
func (h *UserManagementHandler) ListUsers(c *gin.Context) {
	type userRow struct { ID uint `json:"id"`; Email string `json:"email"`; DisplayName string `json:"display_name"`; Status string `json:"status"`; CreatedAt time.Time `json:"created_at"` }
	var users []userRow
	if err:=h.DB.Model(&database.User{}).Select("id,email,display_name,status,created_at").Order("id asc").Scan(&users).Error;err!=nil{c.JSON(http.StatusInternalServerError,gin.H{"error":"users_load_failed"});return}
	out:=make([]gin.H,0,len(users))
	for _,u:=range users{
		var roles []string
		if err:=h.DB.Table("user_roles").Joins("JOIN roles ON roles.id=user_roles.role_id").Where("user_roles.user_id=?",u.ID).Pluck("roles.code",&roles).Error;err!=nil{c.JSON(http.StatusInternalServerError,gin.H{"error":"users_load_failed"});return}
		out=append(out,gin.H{"id":u.ID,"email":u.Email,"display_name":u.DisplayName,"status":u.Status,"created_at":u.CreatedAt,"roles":roles})
	}
	c.JSON(http.StatusOK,gin.H{"data":out})
}
func (h *UserManagementHandler) CreateUser(c *gin.Context) {
	var input createUserInput
	if err:=c.ShouldBindJSON(&input);err!=nil{c.JSON(http.StatusBadRequest,gin.H{"error":"invalid_request"});return}
	email:=strings.ToLower(strings.TrimSpace(input.Email))
	name:=strings.TrimSpace(input.DisplayName)
	roleCode:=strings.TrimSpace(input.RoleCode);if roleCode==""{roleCode="user"}
	if name==""||!roleCodePattern.MatchString(roleCode){c.JSON(http.StatusBadRequest,gin.H{"error":"invalid_user"});return}
	hash,err:=security.HashPassword(input.Password);if err!=nil{c.JSON(http.StatusBadRequest,gin.H{"error":"invalid_password"});return}
	var user database.User
	err=h.DB.Transaction(func(tx *gorm.DB)error{
		var role database.Role
		if err:=tx.Where("code=?",roleCode).First(&role).Error;err!=nil{return err}
		user=database.User{Email:email,DisplayName:name,PasswordHash:hash,Status:"active"}
		if err:=tx.Create(&user).Error;err!=nil{return err}
		return tx.Create(&database.UserRole{UserID:user.ID,RoleID:role.ID}).Error
	})
	if err!=nil{c.JSON(http.StatusConflict,gin.H{"error":"user_create_conflict"});return}
	RecordAudit(h.DB,c,"user.create",strconv.FormatUint(uint64(user.ID),10))
	c.JSON(http.StatusCreated,gin.H{"data":gin.H{"id":user.ID,"email":user.Email,"display_name":user.DisplayName,"status":user.Status,"role":roleCode}})
}
type userStatusInput struct { Status string `json:"status" binding:"required"` }
func (h *UserManagementHandler) UpdateUserStatus(c *gin.Context) {
	id,err:=strconv.ParseUint(c.Param("id"),10,64);if err!=nil||id==0{c.JSON(http.StatusBadRequest,gin.H{"error":"invalid_user_id"});return}
	var input userStatusInput;if err:=c.ShouldBindJSON(&input);err!=nil||(input.Status!="active"&&input.Status!="disabled"){c.JSON(http.StatusBadRequest,gin.H{"error":"invalid_status"});return}
	if uint(id)==c.GetUint("user_id")&&input.Status!="active"{c.JSON(http.StatusConflict,gin.H{"error":"cannot_disable_current_admin"});return}
	var user database.User
	if err:=h.DB.First(&user,id).Error;err!=nil{c.JSON(http.StatusNotFound,gin.H{"error":"user_not_found"});return}
	if input.Status=="disabled" && user.Status=="active"{
		var isAdmin int64
		h.DB.Table("user_roles").Joins("JOIN role_permissions ON role_permissions.role_id=user_roles.role_id").Joins("JOIN permissions ON permissions.id=role_permissions.permission_id").Where("user_roles.user_id=? AND permissions.code='system.admin'",id).Distinct("user_roles.user_id").Count(&isAdmin)
		if isAdmin>0{
			var activeAdmins int64
			h.DB.Table("users").Joins("JOIN user_roles ON user_roles.user_id=users.id").Joins("JOIN role_permissions ON role_permissions.role_id=user_roles.role_id").Joins("JOIN permissions ON permissions.id=role_permissions.permission_id").Where("users.status='active' AND permissions.code='system.admin'").Distinct("users.id").Count(&activeAdmins)
			if activeAdmins<=1{c.JSON(http.StatusConflict,gin.H{"error":"cannot_disable_last_admin"});return}
		}
	}
	if err:=h.DB.Model(&user).Update("status",input.Status).Error;err!=nil{c.JSON(http.StatusInternalServerError,gin.H{"error":"user_status_update_failed"});return}
	if input.Status=="disabled"{now:=time.Now().UTC();_ = h.DB.Model(&database.UserSession{}).Where("user_id=? AND revoked_at IS NULL",user.ID).Update("revoked_at",&now).Error}
	RecordAudit(h.DB,c,"user.status.update",strconv.FormatUint(uint64(user.ID),10)+":"+input.Status)
	c.Status(http.StatusNoContent)
}
type assignRoleInput struct { RoleCode string `json:"role_code" binding:"required"` }
func (h *UserManagementHandler) AssignUserRole(c *gin.Context) {
	id,err:=strconv.ParseUint(c.Param("id"),10,64);if err!=nil||id==0{c.JSON(http.StatusBadRequest,gin.H{"error":"invalid_user_id"});return}
	var input assignRoleInput;if err:=c.ShouldBindJSON(&input);err!=nil||!roleCodePattern.MatchString(input.RoleCode){c.JSON(http.StatusBadRequest,gin.H{"error":"invalid_role"});return}
	var user database.User;var role database.Role
	if err:=h.DB.First(&user,id).Error;err!=nil{c.JSON(http.StatusNotFound,gin.H{"error":"user_not_found"});return}
	if err:=h.DB.Where("code=?",input.RoleCode).First(&role).Error;err!=nil{c.JSON(http.StatusNotFound,gin.H{"error":"role_not_found"});return}
	var oldAdmin int64
	h.DB.Table("user_roles").Joins("JOIN role_permissions ON role_permissions.role_id=user_roles.role_id").Joins("JOIN permissions ON permissions.id=role_permissions.permission_id").Where("user_roles.user_id=? AND permissions.code='system.admin'",id).Distinct("user_roles.user_id").Count(&oldAdmin)
	var newRoleAdmin int64
	h.DB.Table("role_permissions").Joins("JOIN permissions ON permissions.id=role_permissions.permission_id").Where("role_permissions.role_id=? AND permissions.code='system.admin'",role.ID).Count(&newRoleAdmin)
	if oldAdmin>0&&newRoleAdmin==0&&user.Status=="active"{
		var activeAdmins int64
		h.DB.Table("users").Joins("JOIN user_roles ON user_roles.user_id=users.id").Joins("JOIN role_permissions ON role_permissions.role_id=user_roles.role_id").Joins("JOIN permissions ON permissions.id=role_permissions.permission_id").Where("users.status='active' AND permissions.code='system.admin'").Distinct("users.id").Count(&activeAdmins)
		if activeAdmins<=1{c.JSON(http.StatusConflict,gin.H{"error":"cannot_remove_last_admin"});return}
	}
	if err:=h.DB.Transaction(func(tx *gorm.DB)error{
		if err:=tx.Where("user_id=?",user.ID).Delete(&database.UserRole{}).Error;err!=nil{return err}
		return tx.Create(&database.UserRole{UserID:user.ID,RoleID:role.ID}).Error
	});err!=nil{c.JSON(http.StatusInternalServerError,gin.H{"error":"role_assignment_failed"});return}
	RecordAudit(h.DB,c,"user.role.assign",strconv.FormatUint(uint64(user.ID),10)+":"+role.Code)
	c.Status(http.StatusNoContent)
}
func (h *UserManagementHandler) ListRoles(c *gin.Context) {
	var roles []database.Role;if err:=h.DB.Order("id asc").Find(&roles).Error;err!=nil{c.JSON(http.StatusInternalServerError,gin.H{"error":"roles_load_failed"});return}
	out:=make([]gin.H,0,len(roles))
	for _,role:=range roles{var permissions []string;if err:=h.DB.Table("role_permissions").Joins("JOIN permissions ON permissions.id=role_permissions.permission_id").Where("role_permissions.role_id=?",role.ID).Pluck("permissions.code",&permissions).Error;err!=nil{c.JSON(http.StatusInternalServerError,gin.H{"error":"roles_load_failed"});return};out=append(out,gin.H{"id":role.ID,"code":role.Code,"name":role.Name,"description":role.Description,"permissions":permissions})}
	c.JSON(http.StatusOK,gin.H{"data":out})
}
type createRoleInput struct { Code string `json:"code" binding:"required"`; Name string `json:"name" binding:"required"`; Description string `json:"description"`; Permissions []string `json:"permissions"` }
func (h *UserManagementHandler) CreateRole(c *gin.Context) {
	var input createRoleInput;if err:=c.ShouldBindJSON(&input);err!=nil||!roleCodePattern.MatchString(input.Code)||strings.TrimSpace(input.Name)==""{c.JSON(http.StatusBadRequest,gin.H{"error":"invalid_role"});return}
	var role database.Role
	err:=h.DB.Transaction(func(tx *gorm.DB)error{
		role=database.Role{Code:input.Code,Name:strings.TrimSpace(input.Name),Description:strings.TrimSpace(input.Description)}
		if err:=tx.Create(&role).Error;err!=nil{return err}
		for _,code:=range uniqueStrings(input.Permissions){var p database.Permission;if err:=tx.Where("code=?",code).First(&p).Error;err!=nil{return err};if err:=tx.Create(&database.RolePermission{RoleID:role.ID,PermissionID:p.ID}).Error;err!=nil{return err}}
		return nil
	})
	if err!=nil{c.JSON(http.StatusConflict,gin.H{"error":"role_create_conflict"});return}
	RecordAudit(h.DB,c,"role.create",role.Code)
	c.JSON(http.StatusCreated,gin.H{"data":gin.H{"id":role.ID,"code":role.Code,"name":role.Name}})
}
type rolePermissionsInput struct { Permissions []string `json:"permissions"` }
func (h *UserManagementHandler) UpdateRolePermissions(c *gin.Context) {
	id,err:=strconv.ParseUint(c.Param("id"),10,64);if err!=nil||id==0{c.JSON(http.StatusBadRequest,gin.H{"error":"invalid_role_id"});return}
	var role database.Role;if err:=h.DB.First(&role,id).Error;err!=nil{c.JSON(http.StatusNotFound,gin.H{"error":"role_not_found"});return}
	if role.Code=="admin"{c.JSON(http.StatusConflict,gin.H{"error":"built_in_admin_role_is_protected"});return}
	var input rolePermissionsInput;if err:=c.ShouldBindJSON(&input);err!=nil||len(input.Permissions)>100{c.JSON(http.StatusBadRequest,gin.H{"error":"invalid_permissions"});return}
	err=h.DB.Transaction(func(tx *gorm.DB)error{
		if err:=tx.Where("role_id=?",role.ID).Delete(&database.RolePermission{}).Error;err!=nil{return err}
		for _,code:=range uniqueStrings(input.Permissions){var p database.Permission;if err:=tx.Where("code=?",code).First(&p).Error;err!=nil{return err};if err:=tx.Create(&database.RolePermission{RoleID:role.ID,PermissionID:p.ID}).Error;err!=nil{return err}}
		return nil
	})
	if err!=nil{c.JSON(http.StatusBadRequest,gin.H{"error":"unknown_permission_or_update_failed"});return}
	RecordAudit(h.DB,c,"role.permissions.update",role.Code)
	c.Status(http.StatusNoContent)
}
func uniqueStrings(values []string) []string { seen:=map[string]bool{};out:=make([]string,0,len(values));for _,v:=range values{v=strings.TrimSpace(v);if v!=""&&!seen[v]{seen[v]=true;out=append(out,v)}};return out }

type adminSessionOutput struct {
	ID uint `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
	RevokedAt *time.Time `json:"revoked_at"`
}
func (h *UserManagementHandler) ListUserSessions(c *gin.Context) {
	id,err:=strconv.ParseUint(c.Param("id"),10,64);if err!=nil||id==0{c.JSON(http.StatusBadRequest,gin.H{"error":"invalid_user_id"});return}
	var sessions []database.UserSession
	if err:=h.DB.Select("id","created_at","expires_at","revoked_at").Where("user_id=?",id).Order("created_at desc").Limit(100).Find(&sessions).Error;err!=nil{c.JSON(http.StatusInternalServerError,gin.H{"error":"sessions_load_failed"});return}
	out:=make([]adminSessionOutput,0,len(sessions))
	for _,s:=range sessions{out=append(out,adminSessionOutput{ID:s.ID,CreatedAt:s.CreatedAt,ExpiresAt:s.ExpiresAt,RevokedAt:s.RevokedAt})}
	c.JSON(http.StatusOK,gin.H{"data":out})
}
func (h *UserManagementHandler) RevokeSession(c *gin.Context) {
	id,err:=strconv.ParseUint(c.Param("id"),10,64);if err!=nil||id==0{c.JSON(http.StatusBadRequest,gin.H{"error":"invalid_session_id"});return}
	now:=time.Now().UTC()
	result:=h.DB.Model(&database.UserSession{}).Where("id=? AND revoked_at IS NULL",id).Update("revoked_at",&now)
	if result.Error!=nil{c.JSON(http.StatusInternalServerError,gin.H{"error":"session_revoke_failed"});return}
	if result.RowsAffected==0{c.JSON(http.StatusNotFound,gin.H{"error":"session_not_found"});return}
	RecordAudit(h.DB,c,"session.revoke",strconv.FormatUint(id,10))
	c.Status(http.StatusNoContent)
}
func (h *UserManagementHandler) DeleteRole(c *gin.Context) {
	id,err:=strconv.ParseUint(c.Param("id"),10,64);if err!=nil||id==0{c.JSON(http.StatusBadRequest,gin.H{"error":"invalid_role_id"});return}
	var role database.Role;if err:=h.DB.First(&role,id).Error;err!=nil{c.JSON(http.StatusNotFound,gin.H{"error":"role_not_found"});return}
	if role.Code=="admin"||role.Code=="user"{c.JSON(http.StatusConflict,gin.H{"error":"built_in_role_is_protected"});return}
	var assigned int64;if err:=h.DB.Model(&database.UserRole{}).Where("role_id=?",id).Count(&assigned).Error;err!=nil{c.JSON(http.StatusInternalServerError,gin.H{"error":"role_delete_failed"});return}
	if assigned>0{c.JSON(http.StatusConflict,gin.H{"error":"role_is_assigned"});return}
	if err:=h.DB.Transaction(func(tx *gorm.DB)error{
		if err:=tx.Where("role_id=?",id).Delete(&database.RolePermission{}).Error;err!=nil{return err}
		return tx.Delete(&role).Error
	});err!=nil{c.JSON(http.StatusInternalServerError,gin.H{"error":"role_delete_failed"});return}
	RecordAudit(h.DB,c,"role.delete",role.Code)
	c.Status(http.StatusNoContent)
}
