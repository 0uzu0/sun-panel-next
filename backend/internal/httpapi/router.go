package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/0uzu0/sun-panel-next/backend/internal/config"
	"gorm.io/gorm"
)

func NewRouter(db *gorm.DB, cfg config.Config) *gin.Engine {
	if cfg.AppEnv == "production" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery())
	r.GET("/api/v1/health", func(c *gin.Context) {
		sqlDB, err := db.DB()
		if err != nil || sqlDB.Ping() != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unhealthy"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "sun-panel-next"})
	})
	auth := &AuthHandler{DB: db, Cfg: cfg}
	group := r.Group("/api/v1/auth")
	group.POST("/bootstrap", auth.Bootstrap)
	group.POST("/login", auth.Login)
	group.POST("/logout", auth.Logout)
	group.GET("/me", RequireSession(db), auth.Me)
	return r
}
