package httpapi

import (
	"embed"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/0uzu0/sun-panel-next/backend/internal/config"
	"gorm.io/gorm"
)

func NewRouter(db *gorm.DB, cfg config.Config) *gin.Engine {
	if cfg.AppEnv == "production" { gin.SetMode(gin.ReleaseMode) }
	r := gin.New()
	if err := r.SetTrustedProxies(cfg.TrustedProxies); err != nil { panic(err) }
	r.Use(gin.Logger(), gin.Recovery(), SecurityHeaders(cfg.CookieSecure), RequestBodyLimit(12<<20))
	publicDashboard:=&PublicDashboardHandler{DB:db}
	r.GET("/api/v1/public/dashboard",publicDashboard.Get)
	r.GET("/api/v1/health", func(c *gin.Context) {
		sqlDB, err := db.DB()
		if err != nil || sqlDB.Ping() != nil { c.JSON(http.StatusServiceUnavailable, gin.H{"status":"unhealthy"}); return }
		c.JSON(http.StatusOK, gin.H{"status":"ok","service":"sun-panel-next"})
	})
	auth := &AuthHandler{DB:db,Cfg:cfg}
	group := r.Group("/api/v1/auth",SameOriginGuard())
	group.POST("/bootstrap",LoginRateLimit(5,15*time.Minute),auth.Bootstrap)
	group.POST("/login",LoginRateLimit(10,15*time.Minute),auth.Login)
	group.POST("/logout",auth.Logout)
	group.GET("/me",RequireSession(db),auth.Me)
	group.POST("/password",RequireSession(db),SameOriginGuard(),auth.ChangePassword)

	dashboard:=&DashboardHandler{DB:db}
	apps:=&AppHandler{DB:db,started:time.Now()}
	notes:=&QuickNotesHandler{DB:db}
	protected:=r.Group("/api/v1",RequireSession(db),SameOriginGuard())
	protected.GET("/dashboard",dashboard.Get)
	protected.POST("/dashboard/groups",dashboard.CreateGroup)
	protected.PATCH("/dashboard/groups/:id",dashboard.UpdateGroup)
	protected.DELETE("/dashboard/groups/:id",dashboard.DeleteGroup)
	protected.POST("/dashboard/groups/:id/cards",dashboard.CreateCard)
	protected.PATCH("/dashboard/groups/order",dashboard.ReorderGroups)
	protected.PATCH("/dashboard/groups/:id/cards/order",dashboard.ReorderCards)
	protected.PATCH("/dashboard/cards/:cardId",dashboard.UpdateCard)
	protected.DELETE("/dashboard/cards/:cardId",dashboard.DeleteCard)
	protected.GET("/quick-notes",notes.List)
	protected.POST("/quick-notes",notes.Create)
	protected.DELETE("/quick-notes/:id",notes.Delete)
	protected.GET("/apps",apps.List)
	protected.POST("/apps/:key/install",apps.Install)
	protected.DELETE("/apps/:key",apps.Uninstall)
	protected.PATCH("/apps/:key",apps.Update)
	protected.GET("/system/status",RequirePermission(db,"system.read"),apps.SystemStatus)

	admin:=r.Group("/api/v1/admin",RequireSession(db),SameOriginGuard(),RequirePermission(db,"system.admin"))
	admin.GET("/settings",apps.Settings)
	admin.PUT("/settings/:key",apps.UpdateSetting)
	users:=&UserManagementHandler{DB:db}
	admin.GET("/users",users.ListUsers)
	admin.GET("/users/:id/sessions",users.ListUserSessions)
	admin.DELETE("/sessions/:id",users.RevokeSession)
	admin.POST("/users",users.CreateUser)
	admin.PATCH("/users/:id/status",users.UpdateUserStatus)
	admin.PATCH("/users/:id/role",users.AssignUserRole)
	admin.GET("/roles",users.ListRoles)
	admin.POST("/roles",users.CreateRole)
	admin.PUT("/roles/:id/permissions",users.UpdateRolePermissions)
	admin.DELETE("/roles/:id",users.DeleteRole)
	assetOrigin:=cfg.AppBaseURL
	if parsed,err:=url.Parse(cfg.AppBaseURL);err==nil{assetOrigin=parsed.Scheme+"://"+parsed.Host}
	microApps:=&MicroAppHandler{DB:db,StorageDir:cfg.MicroAppStorageDir,AssetOrigin:assetOrigin}
	admin.GET("/micro-apps",microApps.AdminList)
	sources:=&TrustedSourceHandler{DB:db}
	admin.GET("/micro-app-sources",sources.AdminList)
	admin.POST("/micro-app-sources",sources.Create)
	admin.DELETE("/micro-app-sources/:id",sources.Delete)
	protected.GET("/micro-app-sources",sources.List)
	admin.POST("/micro-apps",microApps.Upload)
	admin.PATCH("/micro-apps/:id",microApps.UpdatePackage)
	admin.DELETE("/micro-apps/:id",microApps.Delete)
	protected.GET("/micro-apps",microApps.List)
	protected.POST("/micro-apps/:id/install",microApps.Install)
	protected.DELETE("/micro-apps/:id",microApps.Uninstall)
	protected.PATCH("/micro-apps/:id",microApps.UpdateInstallation)
	protected.GET("/micro-apps/:id/content/*filepath",microApps.ServeContent)
	docker:=&DockerHandler{DB:db,SocketPath:cfg.DockerSocketPath}
	admin.GET("/docker/containers",docker.ListContainers)
	admin.GET("/docker/containers/:id",docker.ContainerDetails)
	admin.POST("/docker/containers/:id/:action",docker.ContainerAction)
	admin.GET("/docker/containers/:id/logs",docker.ContainerLogs)
	admin.GET("/docker/containers/:id/stats",docker.ContainerStats)
	admin.GET("/docker/images",docker.ListImages)

	staticFiles,_:=fs.Sub(embeddedFrontend,"public")
	r.NoRoute(func(c *gin.Context){
		if strings.HasPrefix(c.Request.URL.Path,"/api/"){c.JSON(http.StatusNotFound,gin.H{"error":"not_found"});return}
		requestPath:=strings.TrimPrefix(path.Clean("/"+c.Request.URL.Path),"/")
		if requestPath=="."||requestPath==""{requestPath="index.html"}
		file,err:=staticFiles.Open(requestPath)
		if err!=nil{requestPath="index.html";file,err=staticFiles.Open(requestPath)}
		if err!=nil{c.Status(http.StatusNotFound);return}
		file.Close()
		c.Request.URL.Path="/"+requestPath
		http.FileServer(http.FS(staticFiles)).ServeHTTP(c.Writer,c.Request)
	})
	return r
}

//go:embed all:public
var embeddedFrontend embed.FS

func SecurityHeaders(secure bool) gin.HandlerFunc {
	return func(c *gin.Context){
		c.Header("X-Content-Type-Options","nosniff")
		c.Header("Referrer-Policy","strict-origin-when-cross-origin")
		c.Header("X-Frame-Options","SAMEORIGIN")
		c.Header("Permissions-Policy","camera=(), microphone=(), geolocation=()")
		c.Header("Content-Security-Policy","default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self' data:; connect-src 'self'; frame-src 'self'; object-src 'none'; base-uri 'self'; frame-ancestors 'self'")
		if secure{c.Header("Strict-Transport-Security","max-age=31536000; includeSubDomains")}
		c.Next()
	}
}
