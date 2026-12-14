package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"gorm.io/gorm"
)

func RequirePermission(db *gorm.DB, permission string) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID := c.GetUint("user_id")
		var count int64
		err := db.Table("user_roles").
			Joins("JOIN roles ON roles.id = user_roles.role_id").
			Joins("JOIN role_permissions ON role_permissions.role_id = roles.id").
			Joins("JOIN permissions ON permissions.id = role_permissions.permission_id").
			Where("user_roles.user_id = ? AND permissions.code = ?", userID, permission).
			Count(&count).Error
		if err != nil || count == 0 {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "permission_denied"})
			return
		}
		c.Next()
	}
}

func RecordAudit(db *gorm.DB, c *gin.Context, action, resource string) {
	_ = db.Create(&database.AuditEvent{UserID: c.GetUint("user_id"), Action: action, Resource: resource, IPAddress: c.ClientIP()}).Error
}
