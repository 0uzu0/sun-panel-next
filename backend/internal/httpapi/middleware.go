package httpapi

import (
	"net/http"
	"time"

	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"github.com/0uzu0/sun-panel-next/backend/internal/security"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func RequireSession(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, err := c.Cookie("sunpanel_session")
		if err != nil || token == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		var session database.UserSession
		err = db.Preload("User").Where("token_hash = ? AND revoked_at IS NULL AND expires_at > ?", security.HashToken(token), time.Now().UTC()).First(&session).Error
		if err != nil || session.User.Status != "active" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		c.Set("user_id", session.UserID)
		c.Next()
	}
}
