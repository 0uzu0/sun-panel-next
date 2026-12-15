package httpapi

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/0uzu0/sun-panel-next/backend/internal/config"
	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"github.com/0uzu0/sun-panel-next/backend/internal/security"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type AuthHandler struct {
	DB  *gorm.DB
	Cfg config.Config
}

type bootstrapRequest struct {
	Token       string `json:"token" binding:"required"`
	Email       string `json:"email" binding:"required,email,max=254"`
	DisplayName string `json:"display_name" binding:"required,min=1,max=100"`
	Password    string `json:"password" binding:"required,min=12,max=128"`
}

type loginRequest struct {
	Email    string `json:"email" binding:"required,email,max=254"`
	Password string `json:"password" binding:"required,min=1,max=128"`
}

// dummyPasswordHash makes a failed login cost the same whether or not the
// submitted address belongs to an account, so account names cannot be
// enumerated through response timing.
var dummyPasswordHash = sync.OnceValue(func() string {
	hash, err := security.HashPassword("sun-panel-next-invalid-credential")
	if err != nil {
		return ""
	}
	return hash
})

func (h *AuthHandler) Bootstrap(c *gin.Context) {
	var req bootstrapRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request", "message": "Invalid bootstrap payload"})
		return
	}
	if !constantTimeStringEqual(req.Token, h.Cfg.BootstrapToken) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid_bootstrap_token"})
		return
	}
	hash, err := security.HashPassword(req.Password)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_password", "message": err.Error()})
		return
	}
	var user database.User
	err = h.DB.Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&database.User{}).Count(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			return errBootstrapClosed
		}
		user = database.User{Email: strings.ToLower(strings.TrimSpace(req.Email)), DisplayName: strings.TrimSpace(req.DisplayName), PasswordHash: hash, Status: "active"}
		if err := tx.Create(&user).Error; err != nil {
			return err
		}
		var role database.Role
		if err := tx.Where("code = ?", "admin").First(&role).Error; err != nil {
			return err
		}
		return tx.Create(&database.UserRole{UserID: user.ID, RoleID: role.ID}).Error
	})
	if err != nil {
		if err == errBootstrapClosed {
			c.JSON(http.StatusConflict, gin.H{"error": "bootstrap_closed"})
			return
		}
		c.JSON(http.StatusConflict, gin.H{"error": "bootstrap_failed"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": gin.H{"id": user.ID, "email": user.Email, "display_name": user.DisplayName}})
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
		return
	}
	var user database.User
	err := h.DB.Where("email = ? AND status = ?", strings.ToLower(strings.TrimSpace(req.Email)), "active").First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		_ = security.VerifyPassword(dummyPasswordHash(), req.Password)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid_credentials"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "login_failed"})
		return
	}
	if !security.VerifyPassword(user.PasswordHash, req.Password) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid_credentials"})
		return
	}
	token, tokenHash, err := security.NewSessionToken()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "session_creation_failed"})
		return
	}
	session := database.UserSession{UserID: user.ID, TokenHash: tokenHash, ExpiresAt: time.Now().UTC().Add(time.Duration(h.Cfg.SessionTTLHours) * time.Hour)}
	if err := h.DB.Create(&session).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "session_creation_failed"})
		return
	}
	setSessionCookie(c, h.Cfg, token, h.Cfg.SessionTTLHours*3600)
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"id": user.ID, "email": user.Email, "display_name": user.DisplayName}})
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password" binding:"required,min=1,max=128"`
	NewPassword     string `json:"new_password" binding:"required,min=12,max=128"`
}

func (h *AuthHandler) ChangePassword(c *gin.Context) {
	var input changePasswordRequest
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
		return
	}
	var user database.User
	if err := h.DB.First(&user, c.GetUint("user_id")).Error; err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	if !security.VerifyPassword(user.PasswordHash, input.CurrentPassword) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "current_password_invalid"})
		return
	}
	hash, err := security.HashPassword(input.NewPassword)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_password"})
		return
	}
	token, _ := c.Cookie("sunpanel_session")
	currentHash := security.HashToken(token)
	err = h.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&database.User{}).Where("id = ?", user.ID).Update("password_hash", hash).Error; err != nil {
			return err
		}
		now := time.Now().UTC()
		return tx.Model(&database.UserSession{}).Where("user_id = ? AND token_hash <> ? AND revoked_at IS NULL", user.ID, currentHash).Update("revoked_at", &now).Error
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "password_change_failed"})
		return
	}
	if !auditOK(c, h.DB, "auth.password.change", "user") {
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *AuthHandler) Logout(c *gin.Context) {
	token, _ := c.Cookie("sunpanel_session")
	if token != "" {
		now := time.Now().UTC()
		_ = h.DB.Model(&database.UserSession{}).Where("token_hash = ? AND revoked_at IS NULL", security.HashToken(token)).Update("revoked_at", &now).Error
	}
	setSessionCookie(c, h.Cfg, "", -1)
	c.Status(http.StatusNoContent)
}

func (h *AuthHandler) Me(c *gin.Context) {
	userID, ok := c.Get("user_id")
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	var user database.User
	if err := h.DB.Select("id", "email", "display_name", "created_at").First(&user, userID).Error; err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	var roles []string
	if err := h.DB.Table("user_roles").Joins("JOIN roles ON roles.id = user_roles.role_id").Where("user_roles.user_id = ?", userID).Order("roles.code asc").Pluck("roles.code", &roles).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "user_roles_load_failed"})
		return
	}
	var permissions []string
	if err := h.DB.Table("user_roles").Joins("JOIN role_permissions ON role_permissions.role_id = user_roles.role_id").Joins("JOIN permissions ON permissions.id = role_permissions.permission_id").Where("user_roles.user_id = ?", userID).Distinct("permissions.code").Order("permissions.code asc").Pluck("permissions.code", &permissions).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "user_permissions_load_failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"id": user.ID, "email": user.Email, "display_name": user.DisplayName, "created_at": user.CreatedAt, "roles": roles, "permissions": permissions}})
}

var errBootstrapClosed = &bootstrapClosedError{}

type bootstrapClosedError struct{}

func (*bootstrapClosedError) Error() string { return "bootstrap already completed" }

func constantTimeStringEqual(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	// Compare fixed-width digests so neither the comparison time nor the early
	// exit reveals the configured token length.
	left := sha256.Sum256([]byte(a))
	right := sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(left[:], right[:]) == 1
}
