package httpapi

import (
	"net/http"
	"time"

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
	group.POST("/login", LoginRateLimit(10, 15*time.Minute), auth.Login)
	group.POST("/logout", auth.Logout)
	group.GET("/me", RequireSession(db), auth.Me)
	group.POST("/password", RequireSession(db), SameOriginGuard(), auth.ChangePassword)

	dashboard := &DashboardHandler{DB: db}
	apps := &AppHandler{DB: db, started: time.Now()}
	notes := &QuickNotesHandler{DB: db}
	protected := r.Group("/api/v1", RequireSession(db), SameOriginGuard())
	protected.GET("/dashboard", dashboard.Get)
	protected.POST("/dashboard/groups", dashboard.CreateGroup)
	protected.PATCH("/dashboard/groups/:id", dashboard.UpdateGroup)
	protected.DELETE("/dashboard/groups/:id", dashboard.DeleteGroup)
	protected.POST("/dashboard/groups/:id/cards", dashboard.CreateCard)
	protected.PATCH("/dashboard/groups/order", dashboard.ReorderGroups)
	protected.PATCH("/dashboard/groups/:id/cards/order", dashboard.ReorderCards)
	protected.PATCH("/dashboard/cards/:cardId", dashboard.UpdateCard)
	protected.DELETE("/dashboard/cards/:cardId", dashboard.DeleteCard)
	protected.GET("/quick-notes", notes.List)
	protected.POST("/quick-notes", notes.Create)
	protected.DELETE("/quick-notes/:id", notes.Delete)
	protected.GET("/apps", apps.List)
	protected.POST("/apps/:key/install", apps.Install)
	protected.DELETE("/apps/:key", apps.Uninstall)
	protected.PATCH("/apps/:key", apps.Update)
	protected.GET("/system/status", RequirePermission(db, "system.read"), apps.SystemStatus)

	admin := r.Group("/api/v1/admin", RequireSession(db), RequirePermission(db, "system.admin"))
	admin.GET("/settings", apps.Settings)
	admin.PUT("/settings/:key", apps.UpdateSetting)
	users := &UserManagementHandler{DB: db}
	admin.GET("/users", users.ListUsers)
	admin.POST("/users", users.CreateUser)
	admin.PATCH("/users/:id/status", users.UpdateUserStatus)
	admin.PATCH("/users/:id/role", users.AssignUserRole)
	admin.GET("/roles", users.ListRoles)
	admin.POST("/roles", users.CreateRole)
	admin.PUT("/roles/:id/permissions", users.UpdateRolePermissions)
	microApps := &MicroAppHandler{DB: db, StorageDir: cfg.MicroAppStorageDir}
	admin.GET("/micro-apps", microApps.AdminList)
	admin.POST("/micro-apps", microApps.Upload)
	admin.DELETE("/micro-apps/:id", microApps.Delete)
	protected.GET("/micro-apps", microApps.List)
	protected.POST("/micro-apps/:id/install", microApps.Install)
	protected.DELETE("/micro-apps/:id", microApps.Uninstall)
	protected.PATCH("/micro-apps/:id", microApps.UpdateInstallation)
	protected.GET("/micro-apps/:id/content/*filepath", microApps.ServeContent)
	docker := &DockerHandler{DB: db, SocketPath: cfg.DockerSocketPath}
	admin.GET("/docker/containers", docker.ListContainers)
	admin.GET("/docker/containers/:id", docker.ContainerDetails)
	admin.POST("/docker/containers/:id/:action", docker.ContainerAction)
	admin.GET("/docker/containers/:id/logs", docker.ContainerLogs)
	admin.GET("/docker/containers/:id/stats", docker.ContainerStats)
	admin.GET("/docker/images", docker.ListImages)
	return r
}
