package httpapi

import "github.com/gin-gonic/gin"

// Version is the application version reported by /api/v1/health. Release
// builds stamp it from the repository VERSION file with
//
//	-ldflags "-X main.version=$(cat VERSION)"
//
// and main copies that value here; "dev" only shows up in untagged local
// builds.
var Version = "dev"

func healthResponse() gin.H {
	return gin.H{"status": "ok", "service": "sun-panel-next", "version": Version}
}
