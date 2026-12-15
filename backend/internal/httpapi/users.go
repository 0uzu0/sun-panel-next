package httpapi

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"github.com/0uzu0/sun-panel-next/backend/internal/security"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type UserManagementHandler struct{ DB *gorm.DB }

var roleCodePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,63}$`)

type createUserInput struct {
	Email       string `json:"email" binding:"required,email,max=254"`
	DisplayName string `json:"display_name" binding:"required,min=1,max=100"`
	Password    string `json:"password" binding:"required,min=12,max=128"`
	RoleCode    string `json:"role_code"`
}

var (
	errUserExists        = errors.New("user already exists")
	errUnknownPermission = errors.New("unknown permission code")
)

func (h *UserManagementHandler) ListUsers(c *gin.Context) {
	page, ok := parsePageQuery(c)
	if !ok {
		return
	}
	type userRow struct {
		ID          uint      `json:"id"`
		Email       string    `json:"email"`
		DisplayName string    `json:"display_name"`
		Status      string    `json:"status"`
		CreatedAt   time.Time `json:"created_at"`
	}
	var total int64
	if err := h.DB.Model(&database.User{}).Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "users_load_failed"})
		return
	}
	var users []userRow
	if err := h.DB.Model(&database.User{}).Select("id,email,display_name,status,created_at").Order("id asc").Offset(page.offset()).Limit(page.PerPage).Scan(&users).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "users_load_failed"})
		return
	}
	out := make([]gin.H, 0, len(users))
	for _, u := range users {
		var roles []string
		if err := h.DB.Table("user_roles").Joins("JOIN roles ON roles.id=user_roles.role_id").Where("user_roles.user_id=?", u.ID).Pluck("roles.code", &roles).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "users_load_failed"})
			return
		}
		out = append(out, gin.H{"id": u.ID, "email": u.Email, "display_name": u.DisplayName, "status": u.Status, "created_at": u.CreatedAt, "roles": roles})
	}
	c.JSON(http.StatusOK, gin.H{"data": out, "total": total, "page": page.Page, "per_page": page.PerPage})
}
func (h *UserManagementHandler) CreateUser(c *gin.Context) {
	var input createUserInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
		return
	}
	email := strings.ToLower(strings.TrimSpace(input.Email))
	name := strings.TrimSpace(input.DisplayName)
	roleCode := strings.TrimSpace(input.RoleCode)
	if roleCode == "" {
		roleCode = "user"
	}
	if name == "" || !roleCodePattern.MatchString(roleCode) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_user"})
		return
	}
	hash, err := security.HashPassword(input.Password)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_password"})
		return
	}
	var user database.User
	err = h.DB.Transaction(func(tx *gorm.DB) error {
		var existing int64
		if err := tx.Model(&database.User{}).Where("email = ?", email).Count(&existing).Error; err != nil {
			return err
		}
		if existing > 0 {
			return errUserExists
		}
		var role database.Role
		if err := tx.Where("code=?", roleCode).First(&role).Error; err != nil {
			return err
		}
		user = database.User{Email: email, DisplayName: name, PasswordHash: hash, Status: "active"}
		if err := tx.Create(&user).Error; err != nil {
			return err
		}
		return tx.Create(&database.UserRole{UserID: user.ID, RoleID: role.ID}).Error
	})
	if errors.Is(err, errUserExists) {
		c.JSON(http.StatusConflict, gin.H{"error": "user_create_conflict"})
		return
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_role"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "user_create_failed"})
		return
	}
	if !auditOK(c, h.DB, "user.create", strconv.FormatUint(uint64(user.ID), 10)) {
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": gin.H{"id": user.ID, "email": user.Email, "display_name": user.DisplayName, "status": user.Status, "role": roleCode}})
}

type userStatusInput struct {
	Status string `json:"status" binding:"required"`
}

var errLastActiveAdmin = errors.New("cannot remove the last active administrator")

// lockAdminInvariant serializes all changes that could remove the final effective
// system.admin principal. The no-op row update obtains a write lock on both SQLite
// and MySQL, avoiding a count-then-update race between concurrent administrators.
func lockAdminInvariant(tx *gorm.DB) error {
	return tx.Model(&database.Role{}).Where("code = ?", "admin").UpdateColumn("updated_at", gorm.Expr("updated_at")).Error
}

func countActiveAdmins(tx *gorm.DB) (int64, error) {
	var count int64
	err := tx.Table("users").
		Joins("JOIN user_roles ON user_roles.user_id = users.id").
		Joins("JOIN role_permissions ON role_permissions.role_id = user_roles.role_id").
		Joins("JOIN permissions ON permissions.id = role_permissions.permission_id").
		Where("users.status = ? AND permissions.code = ?", "active", "system.admin").
		Distinct("users.id").Count(&count).Error
	return count, err
}

func userHasAdminPermission(tx *gorm.DB, userID uint) (bool, error) {
	var count int64
	err := tx.Table("user_roles").
		Joins("JOIN role_permissions ON role_permissions.role_id = user_roles.role_id").
		Joins("JOIN permissions ON permissions.id = role_permissions.permission_id").
		Where("user_roles.user_id = ? AND permissions.code = ?", userID, "system.admin").
		Distinct("user_roles.user_id").Count(&count).Error
	return count > 0, err
}

func (h *UserManagementHandler) UpdateUserStatus(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_user_id"})
		return
	}
	var input userStatusInput
	if err := c.ShouldBindJSON(&input); err != nil || (input.Status != "active" && input.Status != "disabled") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_status"})
		return
	}
	if uint(id) == c.GetUint("user_id") && input.Status != "active" {
		c.JSON(http.StatusConflict, gin.H{"error": "cannot_disable_current_admin"})
		return
	}
	var user database.User
	err = h.DB.Transaction(func(tx *gorm.DB) error {
		if err := lockAdminInvariant(tx); err != nil {
			return err
		}
		if err := tx.First(&user, id).Error; err != nil {
			return err
		}
		if input.Status == "disabled" && user.Status == "active" {
			isAdmin, err := userHasAdminPermission(tx, user.ID)
			if err != nil {
				return err
			}
			if isAdmin {
				activeAdmins, err := countActiveAdmins(tx)
				if err != nil {
					return err
				}
				if activeAdmins <= 1 {
					return errLastActiveAdmin
				}
			}
		}
		if err := tx.Model(&database.User{}).Where("id = ?", user.ID).Update("status", input.Status).Error; err != nil {
			return err
		}
		if input.Status == "disabled" {
			now := time.Now().UTC()
			if err := tx.Model(&database.UserSession{}).Where("user_id = ? AND revoked_at IS NULL", user.ID).Update("revoked_at", &now).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if errors.Is(err, errLastActiveAdmin) {
		c.JSON(http.StatusConflict, gin.H{"error": "cannot_disable_last_admin"})
		return
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "user_not_found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "user_status_update_failed"})
		return
	}
	if !auditOK(c, h.DB, "user.status.update", strconv.FormatUint(id, 10)+":"+input.Status) {
		return
	}
	c.Status(http.StatusNoContent)
}

type resetPasswordInput struct {
	Password string `json:"password" binding:"required,min=12,max=128"`
}

// ResetUserPassword lets a system administrator set a new password for another
// account and revokes every existing session of that account. It is the only
// recovery path when an administrator loses their password, because
// AuthHandler.ChangePassword requires the current password.
func (h *UserManagementHandler) ResetUserPassword(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_user_id"})
		return
	}
	var input resetPasswordInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
		return
	}
	hash, err := security.HashPassword(input.Password)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_password"})
		return
	}
	var user database.User
	err = h.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.First(&user, id).Error; err != nil {
			return err
		}
		if err := tx.Model(&database.User{}).Where("id = ?", user.ID).Update("password_hash", hash).Error; err != nil {
			return err
		}
		now := time.Now().UTC()
		return tx.Model(&database.UserSession{}).Where("user_id = ? AND revoked_at IS NULL", user.ID).Update("revoked_at", &now).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "user_not_found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "password_reset_failed"})
		return
	}
	if !auditOK(c, h.DB, "user.password.reset", strconv.FormatUint(id, 10)) {
		return
	}
	c.Status(http.StatusNoContent)
}

type assignRoleInput struct {
	RoleCode string `json:"role_code" binding:"required"`
}

func (h *UserManagementHandler) AssignUserRole(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_user_id"})
		return
	}
	var input assignRoleInput
	if err := c.ShouldBindJSON(&input); err != nil || !roleCodePattern.MatchString(input.RoleCode) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_role"})
		return
	}
	var user database.User
	var role database.Role
	err = h.DB.Transaction(func(tx *gorm.DB) error {
		if err := lockAdminInvariant(tx); err != nil {
			return err
		}
		if err := tx.First(&user, id).Error; err != nil {
			return err
		}
		if err := tx.Where("code = ?", input.RoleCode).First(&role).Error; err != nil {
			return err
		}
		oldAdmin, err := userHasAdminPermission(tx, user.ID)
		if err != nil {
			return err
		}
		var newRoleAdmin int64
		if err := tx.Table("role_permissions").Joins("JOIN permissions ON permissions.id = role_permissions.permission_id").
			Where("role_permissions.role_id = ? AND permissions.code = ?", role.ID, "system.admin").Count(&newRoleAdmin).Error; err != nil {
			return err
		}
		if oldAdmin && newRoleAdmin == 0 && user.Status == "active" {
			activeAdmins, err := countActiveAdmins(tx)
			if err != nil {
				return err
			}
			if activeAdmins <= 1 {
				return errLastActiveAdmin
			}
		}
		if err := tx.Where("user_id = ?", user.ID).Delete(&database.UserRole{}).Error; err != nil {
			return err
		}
		return tx.Create(&database.UserRole{UserID: user.ID, RoleID: role.ID}).Error
	})
	if errors.Is(err, errLastActiveAdmin) {
		c.JSON(http.StatusConflict, gin.H{"error": "cannot_remove_last_admin"})
		return
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "user_or_role_not_found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "role_assignment_failed"})
		return
	}
	if !auditOK(c, h.DB, "user.role.assign", strconv.FormatUint(id, 10)+":"+role.Code) {
		return
	}
	c.Status(http.StatusNoContent)
}
func (h *UserManagementHandler) ListRoles(c *gin.Context) {
	var roles []database.Role
	if err := h.DB.Order("id asc").Find(&roles).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "roles_load_failed"})
		return
	}
	out := make([]gin.H, 0, len(roles))
	for _, role := range roles {
		var permissions []string
		if err := h.DB.Table("role_permissions").Joins("JOIN permissions ON permissions.id=role_permissions.permission_id").Where("role_permissions.role_id=?", role.ID).Pluck("permissions.code", &permissions).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "roles_load_failed"})
			return
		}
		out = append(out, gin.H{"id": role.ID, "code": role.Code, "name": role.Name, "description": role.Description, "permissions": permissions})
	}
	c.JSON(http.StatusOK, gin.H{"data": out})
}

type createRoleInput struct {
	Code        string   `json:"code" binding:"required"`
	Name        string   `json:"name" binding:"required"`
	Description string   `json:"description"`
	Permissions []string `json:"permissions"`
}

func (h *UserManagementHandler) CreateRole(c *gin.Context) {
	var input createRoleInput
	if err := c.ShouldBindJSON(&input); err != nil || !roleCodePattern.MatchString(input.Code) || strings.TrimSpace(input.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_role"})
		return
	}
	var role database.Role
	err := h.DB.Transaction(func(tx *gorm.DB) error {
		role = database.Role{Code: input.Code, Name: strings.TrimSpace(input.Name), Description: strings.TrimSpace(input.Description)}
		if err := tx.Create(&role).Error; err != nil {
			return err
		}
		for _, code := range uniqueStrings(input.Permissions) {
			var p database.Permission
			if err := tx.Where("code=?", code).First(&p).Error; err != nil {
				return err
			}
			if err := tx.Create(&database.RolePermission{RoleID: role.ID, PermissionID: p.ID}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "role_create_conflict"})
		return
	}
	if !auditOK(c, h.DB, "role.create", role.Code) {
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": gin.H{"id": role.ID, "code": role.Code, "name": role.Name}})
}

type rolePermissionsInput struct {
	Permissions []string `json:"permissions"`
}

func (h *UserManagementHandler) UpdateRolePermissions(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_role_id"})
		return
	}
	var input rolePermissionsInput
	if err := c.ShouldBindJSON(&input); err != nil || len(input.Permissions) > 100 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_permissions"})
		return
	}
	var role database.Role
	err = h.DB.Transaction(func(tx *gorm.DB) error {
		if err := lockAdminInvariant(tx); err != nil {
			return err
		}
		if err := tx.First(&role, id).Error; err != nil {
			return err
		}
		if role.Code == "admin" {
			return gorm.ErrInvalidData
		}
		if err := tx.Where("role_id = ?", role.ID).Delete(&database.RolePermission{}).Error; err != nil {
			return err
		}
		for _, code := range uniqueStrings(input.Permissions) {
			var permission database.Permission
			if err := tx.Where("code = ?", code).First(&permission).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return errUnknownPermission
				}
				return err
			}
			if err := tx.Create(&database.RolePermission{RoleID: role.ID, PermissionID: permission.ID}).Error; err != nil {
				return err
			}
		}
		activeAdmins, err := countActiveAdmins(tx)
		if err != nil {
			return err
		}
		if activeAdmins == 0 {
			return errLastActiveAdmin
		}
		return nil
	})
	if errors.Is(err, gorm.ErrInvalidData) {
		c.JSON(http.StatusConflict, gin.H{"error": "built_in_admin_role_is_protected"})
		return
	}
	if errors.Is(err, errLastActiveAdmin) {
		c.JSON(http.StatusConflict, gin.H{"error": "cannot_remove_last_admin"})
		return
	}
	if errors.Is(err, errUnknownPermission) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "unknown_permission_or_update_failed"})
		return
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "role_not_found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "role_permissions_update_failed"})
		return
	}
	if !auditOK(c, h.DB, "role.permissions.update", role.Code) {
		return
	}
	c.Status(http.StatusNoContent)
}
func uniqueStrings(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

type adminSessionOutput struct {
	ID        uint       `json:"id"`
	CreatedAt time.Time  `json:"created_at"`
	ExpiresAt time.Time  `json:"expires_at"`
	RevokedAt *time.Time `json:"revoked_at"`
}

func (h *UserManagementHandler) ListUserSessions(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_user_id"})
		return
	}
	var sessions []database.UserSession
	if err := h.DB.Select("id", "created_at", "expires_at", "revoked_at").Where("user_id=?", id).Order("created_at desc").Limit(100).Find(&sessions).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "sessions_load_failed"})
		return
	}
	out := make([]adminSessionOutput, 0, len(sessions))
	for _, s := range sessions {
		out = append(out, adminSessionOutput{ID: s.ID, CreatedAt: s.CreatedAt, ExpiresAt: s.ExpiresAt, RevokedAt: s.RevokedAt})
	}
	c.JSON(http.StatusOK, gin.H{"data": out})
}
func (h *UserManagementHandler) RevokeSession(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_session_id"})
		return
	}
	now := time.Now().UTC()
	result := h.DB.Model(&database.UserSession{}).Where("id=? AND revoked_at IS NULL", id).Update("revoked_at", &now)
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "session_revoke_failed"})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "session_not_found"})
		return
	}
	if !auditOK(c, h.DB, "session.revoke", strconv.FormatUint(id, 10)) {
		return
	}
	c.Status(http.StatusNoContent)
}
func (h *UserManagementHandler) DeleteRole(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_role_id"})
		return
	}
	var role database.Role
	if err := h.DB.First(&role, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "role_not_found"})
		return
	}
	if role.Code == "admin" || role.Code == "user" {
		c.JSON(http.StatusConflict, gin.H{"error": "built_in_role_is_protected"})
		return
	}
	var assigned int64
	if err := h.DB.Model(&database.UserRole{}).Where("role_id=?", id).Count(&assigned).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "role_delete_failed"})
		return
	}
	if assigned > 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "role_is_assigned"})
		return
	}
	if err := h.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("role_id=?", id).Delete(&database.RolePermission{}).Error; err != nil {
			return err
		}
		return tx.Delete(&role).Error
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "role_delete_failed"})
		return
	}
	if !auditOK(c, h.DB, "role.delete", role.Code) {
		return
	}
	c.Status(http.StatusNoContent)
}
