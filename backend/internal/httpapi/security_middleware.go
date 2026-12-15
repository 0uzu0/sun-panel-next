package httpapi

import (
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/0uzu0/sun-panel-next/backend/internal/config"
	"github.com/gin-gonic/gin"
)

type loginAttempt struct {
	started time.Time
	count   int
}

// LoginRateLimit applies a per-client-IP request window to the public login endpoint.
// It deliberately limits all attempts, including successful ones, to bound password guessing.
func LoginRateLimit(limit int, window time.Duration) gin.HandlerFunc {
	return ipRateLimit(limit, window, "login_rate_limited")
}

// PublicRateLimit bounds anonymous read traffic (public dashboard and
// published settings) from a single client IP. Like LoginRateLimit it is an in-process
// window, so it protects a single instance; a reverse proxy should add its own
// limit for multi-replica deployments.
func PublicRateLimit(limit int, window time.Duration) gin.HandlerFunc {
	return ipRateLimit(limit, window, "rate_limited")
}

func ipRateLimit(limit int, window time.Duration, errorCode string) gin.HandlerFunc {
	var mu sync.Mutex
	attempts := make(map[string]loginAttempt)
	lastSweep := time.Now()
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
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": errorCode})
			return
		}
		entry.count++
		attempts[ip] = entry
		// Keep the in-memory limiter bounded under changing source addresses. The
		// sweep is rate limited: otherwise every request from a new address scans
		// the whole map while holding the mutex, which a distributed source could
		// use to burn CPU on the login path.
		if len(attempts) > 4096 && now.Sub(lastSweep) >= time.Minute {
			lastSweep = now
			for key, value := range attempts {
				if now.Sub(value.started) >= window {
					delete(attempts, key)
				}
			}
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
