package httpapi

import (
	"embed"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/0uzu0/sun-panel-next/backend/internal/config"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func NewRouter(db *gorm.DB, cfg config.Config) *gin.Engine {
	if cfg.AppEnv == "production" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	// Proxy-aware client IP handling is intentionally disabled. The app must
	// use the direct peer address and ignore client-supplied forwarding headers.
	r.ForwardedByClientIP = false
	r.Use(gin.Logger(), gin.Recovery(), SecurityHeaders(cfg.CookieSecure), RequestBodyLimit(12<<20))
	publicDashboard := &PublicDashboardHandler{DB: db}
	r.GET("/api/v1/public/dashboard", PublicRateLimit(120, time.Minute), publicDashboard.Get)
	icons := &IconHandler{DB: db, StorageDir: cfg.IconStorageDir}
	r.GET("/api/v1/uploads/icons/:name", icons.Serve)
	wallpapers := &WallpaperHandler{DB: db, StorageDir: cfg.WallpaperStorageDir}
	r.GET("/api/v1/uploads/wallpapers/:name", wallpapers.Serve)
	r.GET("/api/v1/health", func(c *gin.Context) {
		sqlDB, err := db.DB()
		if err != nil || sqlDB.Ping() != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unhealthy"})
			return
		}
		c.JSON(http.StatusOK, healthResponse())
	})
	auth := &AuthHandler{DB: db, Cfg: cfg}
	group := r.Group("/api/v1/auth", SameOriginGuard())
	group.POST("/bootstrap", LoginRateLimit(5, 15*time.Minute), auth.Bootstrap)
	group.POST("/login", LoginRateLimit(10, 15*time.Minute), auth.Login)
	group.POST("/logout", auth.Logout)
	group.GET("/me", RequireSession(db), auth.Me)
	group.POST("/password", RequireSession(db), SameOriginGuard(), auth.ChangePassword)

	dashboard := &DashboardHandler{DB: db}
	apps := &AppHandler{DB: db, started: time.Now()}
	notes := &QuickNotesHandler{DB: db}
	protected := r.Group("/api/v1", RequireSession(db), SameOriginGuard())
	protected.GET("/dashboard", RequirePermission(db, "dashboard.read"), dashboard.Get)
	protected.POST("/dashboard/groups", RequirePermission(db, "dashboard.write"), dashboard.CreateGroup)
	protected.PATCH("/dashboard/groups/:id", RequirePermission(db, "dashboard.write"), dashboard.UpdateGroup)
	protected.DELETE("/dashboard/groups/:id", RequirePermission(db, "dashboard.write"), dashboard.DeleteGroup)
	protected.POST("/dashboard/groups/:id/cards", RequirePermission(db, "dashboard.write"), dashboard.CreateCard)
	protected.PATCH("/dashboard/groups/order", RequirePermission(db, "dashboard.write"), dashboard.ReorderGroups)
	protected.PATCH("/dashboard/groups/:id/cards/order", RequirePermission(db, "dashboard.write"), dashboard.ReorderCards)
	protected.PATCH("/dashboard/cards/:cardId", RequirePermission(db, "dashboard.write"), dashboard.UpdateCard)
	protected.PATCH("/dashboard/monitor-layout", RequirePermission(db, "dashboard.write"), dashboard.UpdateMonitorLayout)
	protected.PATCH("/dashboard/cards/:cardId/move", RequirePermission(db, "dashboard.write"), dashboard.MoveCard)
	protected.DELETE("/dashboard/cards/:cardId", RequirePermission(db, "dashboard.write"), dashboard.DeleteCard)
	networkRules := &NetworkRulesHandler{DB: db}
	protected.GET("/network-rules", RequirePermission(db, "dashboard.read"), networkRules.List)
	protected.PUT("/network-rules", RequirePermission(db, "dashboard.write"), networkRules.Replace)
	protected.GET("/quick-notes", RequirePermission(db, "dashboard.read"), notes.List)
	protected.POST("/quick-notes", RequirePermission(db, "dashboard.write"), notes.Create)
	protected.DELETE("/quick-notes/:id", RequirePermission(db, "dashboard.write"), notes.Delete)
	protected.GET("/apps", RequirePermission(db, "dashboard.read"), apps.List)
	protected.POST("/apps/:key/install", RequirePermission(db, "dashboard.write"), apps.Install)
	protected.DELETE("/apps/:key", RequirePermission(db, "dashboard.write"), apps.Uninstall)
	protected.PATCH("/apps/:key", RequirePermission(db, "dashboard.write"), apps.Update)
	protected.GET("/system/status", RequirePermission(db, "system.read"), apps.SystemStatus)
	r.GET("/api/v1/public/settings", PublicRateLimit(120, time.Minute), apps.PublicSettings)
	protected.POST("/uploads/icons", icons.Upload)
	protected.GET("/icons", icons.List)
	protected.DELETE("/icons", icons.Delete)
	importer := NewImportHandler(db)
	protected.POST("/import/bookmarks", RequirePermission(db, "dashboard.write"), importer.Bookmarks)
	protected.POST("/import/v1", RequirePermission(db, "dashboard.write"), importer.V1)

	admin := r.Group("/api/v1/admin", RequireSession(db), SameOriginGuard(), RequirePermission(db, "system.admin"))
	admin.GET("/settings", apps.Settings)
	admin.PUT("/settings/:key", apps.UpdateSetting)
	luckySync := &LuckyHandler{DB: db}
	admin.GET("/lucky/config", luckySync.Config)
	admin.PATCH("/lucky/config", luckySync.UpdateConfig)
	admin.POST("/lucky/sync", luckySync.Sync)
	admin.GET("/lucky/missing-cards", luckySync.MissingCards)
	admin.DELETE("/lucky/missing-cards", luckySync.DeleteMissing)
	admin.GET("/wallpapers", wallpapers.List)
	admin.POST("/wallpapers", wallpapers.Upload)
	admin.DELETE("/wallpapers/:name", wallpapers.Delete)
	users := &UserManagementHandler{DB: db}
	admin.GET("/users", users.ListUsers)
	admin.GET("/users/:id/sessions", users.ListUserSessions)
	admin.DELETE("/sessions/:id", users.RevokeSession)
	admin.POST("/users", users.CreateUser)
	admin.PATCH("/users/:id/status", users.UpdateUserStatus)
	admin.PATCH("/users/:id/role", users.AssignUserRole)
	admin.PUT("/users/:id/password", users.ResetUserPassword)
	admin.GET("/roles", users.ListRoles)
	admin.POST("/roles", users.CreateRole)
	admin.PUT("/roles/:id/permissions", users.UpdateRolePermissions)
	admin.DELETE("/roles/:id", users.DeleteRole)
	assetOrigin := cfg.AppBaseURL
	if parsed, err := url.Parse(cfg.AppBaseURL); err == nil {
		assetOrigin = parsed.Scheme + "://" + parsed.Host
	}
	microApps := &MicroAppHandler{DB: db, StorageDir: cfg.MicroAppStorageDir, AssetOrigin: assetOrigin}
	admin.GET("/micro-apps", microApps.AdminList)
	sources := &TrustedSourceHandler{DB: db}
	admin.GET("/micro-app-sources", sources.AdminList)
	admin.POST("/micro-app-sources", sources.Create)
	admin.DELETE("/micro-app-sources/:id", sources.Delete)
	protected.GET("/micro-app-sources", RequirePermission(db, "dashboard.read"), sources.List)
	admin.POST("/micro-apps", microApps.Upload)
	admin.PATCH("/micro-apps/:id", microApps.UpdatePackage)
	admin.DELETE("/micro-apps/:id", microApps.Delete)
	protected.GET("/micro-apps", RequirePermission(db, "dashboard.read"), microApps.List)
	protected.POST("/micro-apps/:id/install", RequirePermission(db, "dashboard.write"), microApps.Install)
	protected.DELETE("/micro-apps/:id", RequirePermission(db, "dashboard.write"), microApps.Uninstall)
	protected.PATCH("/micro-apps/:id", RequirePermission(db, "dashboard.write"), microApps.UpdateInstallation)
	protected.GET("/micro-apps/:id/content/*filepath", RequirePermission(db, "dashboard.read"), microApps.ServeContent)
	r.GET("/api/v1/micro-apps/sdk.js", microApps.SDK)
	// Platform API (manifest v2): everything is scoped to the caller's own
	// installation and the capability the package declared.
	protected.GET("/micro-apps/:id/data", RequirePermission(db, "dashboard.read"), microApps.ListData)
	protected.PUT("/micro-apps/:id/data/:key", RequirePermission(db, "dashboard.read"), microApps.SetData)
	protected.DELETE("/micro-apps/:id/data/:key", RequirePermission(db, "dashboard.read"), microApps.DeleteData)
	protected.GET("/micro-apps/:id/settings", RequirePermission(db, "dashboard.read"), microApps.Settings)
	protected.PUT("/micro-apps/:id/settings", RequirePermission(db, "dashboard.read"), microApps.UpdateSettings)
	protected.GET("/micro-apps/:id/platform/notes", RequirePermission(db, "dashboard.read"), microApps.PlatformNotes)
	protected.GET("/micro-apps/:id/platform/dashboard", RequirePermission(db, "dashboard.read"), microApps.PlatformDashboard)
	// Network proxy (manifest v2 "network" permission): requests travel through
	// the backend so the sandboxed iframe never talks to the internet directly.
	protected.POST("/micro-apps/:id/network", RequirePermission(db, "dashboard.read"), microApps.NetworkProxy)
	r.NoRoute(func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/api/") {
			c.JSON(http.StatusNotFound, gin.H{"error": "not_found"})
			return
		}
		requestPath := strings.TrimPrefix(path.Clean("/"+c.Request.URL.Path), "/")
		if requestPath == "." || requestPath == "" {
			requestPath = "index.html"
		}
		content, err := fs.ReadFile(embeddedFrontend, "public/"+requestPath)
		if err != nil {
			if path.Ext(requestPath) != "" {
				c.Status(http.StatusNotFound)
				return
			}
			requestPath = "index.html"
			content, err = fs.ReadFile(embeddedFrontend, "public/index.html")
		}
		if err != nil {
			c.Status(http.StatusNotFound)
			return
		}
		contentType := mime.TypeByExtension(path.Ext(requestPath))
		if contentType == "" {
			contentType = "application/octet-stream"
		}
		c.Data(http.StatusOK, contentType, content)
	})
	return r
}

//go:embed all:public
var embeddedFrontend embed.FS

func SecurityHeaders(secure bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Referrer-Policy", "strict-origin-when-cross-origin")
		c.Header("X-Frame-Options", "SAMEORIGIN")
		c.Header("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		c.Header("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: https:; font-src 'self' data:; connect-src 'self'; frame-src 'self' http: https:; object-src 'none'; base-uri 'self'; frame-ancestors 'self'")
		if secure {
			c.Header("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		c.Next()
	}
}
