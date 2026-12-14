package httpapi

import (
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/0uzu0/sun-panel-next/backend/internal/config"
)

type loginAttempt struct {
	started time.Time
	count   int
}

// LoginRateLimit applies a per-client-IP request window to the public login endpoint.
// It deliberately limits all attempts, including successful ones, to bound password guessing.
func LoginRateLimit(limit int, window time.Duration) gin.HandlerFunc {
	var mu sync.Mutex
	attempts := make(map[string]loginAttempt)
	return func(c *gin.Context) {
		now := time.Now()
		ip := c.ClientIP()
		mu.Lock()
		entry := attempts[ip]
		if entry.started.IsZero() || now.Sub(entry.started) >= window {
			entry = loginAttempt{started: now}
		}
		if entry.count >= limit {
			mu.Unlock()
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "login_rate_limited"})
			return
		}
		entry.count++
		attempts[ip] = entry
		// Keep the in-memory limiter bounded under changing source addresses.
		if len(attempts) > 4096 {
			var oldestIP string
			var oldest time.Time
			for key, value := range attempts {
				if oldestIP == "" || value.started.Before(oldest) {
					oldestIP, oldest = key, value.started
				}
			}
			if oldestIP != "" {
				delete(attempts, oldestIP)
			}
		}
		mu.Unlock()
		c.Next()
	}
}

// SameOriginGuard blocks cross-origin browser writes to cookie-authenticated APIs.
// Requests without Origin (for non-browser clients) remain supported.
func SameOriginGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		switch c.Request.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			c.Next()
			return
		}
		origin := c.GetHeader("Origin")
		if origin == "" {
			c.Next()
			return
		}
		parsed, err := url.Parse(origin)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") ||
			parsed.Host == "" || parsed.User != nil || parsed.Path != "" ||
			parsed.RawQuery != "" || parsed.Fragment != "" ||
			!strings.EqualFold(parsed.Host, c.Request.Host) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "cross_origin_request"})
			return
		}
		c.Next()
	}
}

func setSessionCookie(c *gin.Context, cfg config.Config, value string, maxAge int) {
	sameSite := http.SameSiteStrictMode
	switch strings.ToLower(cfg.CookieSameSite) {
	case "lax":
		sameSite = http.SameSiteLaxMode
	case "none":
		sameSite = http.SameSiteNoneMode
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name: "sunpanel_session", Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: cfg.CookieSecure, SameSite: sameSite,
	})
}

func RequestBodyLimit(limit int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		c.Next()
	}
}
