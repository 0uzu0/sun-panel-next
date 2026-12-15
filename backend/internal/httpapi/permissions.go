package httpapi

import (
	"net/http"

	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"github.com/gin-gonic/gin"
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

// RecordAudit writes an audit event and returns any persistence error. Audit is
// fail-closed: a caller that changed state must not report success when the
// event could not be recorded, otherwise an operator would have no trace of it.
func RecordAudit(db *gorm.DB, c *gin.Context, action, resource string) error {
	return db.Create(&database.AuditEvent{UserID: c.GetUint("user_id"), Action: action, Resource: resource, IPAddress: c.ClientIP()}).Error
}

// auditOK records the audit event and, when that fails, answers 500
// audit_failed. It reports whether the caller may continue to its success
// response.
func auditOK(c *gin.Context, db *gorm.DB, action, resource string) bool {
	if err := RecordAudit(db, c, action, resource); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "audit_failed"})
		return false
	}
	return true
}
