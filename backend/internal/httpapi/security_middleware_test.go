package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/0uzu0/sun-panel-next/backend/internal/config"
	"github.com/gin-gonic/gin"
)

func TestLoginRateLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/login", LoginRateLimit(2, time.Minute), func(c *gin.Context) { c.Status(http.StatusNoContent) })
	for i := 0; i < 2; i++ {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/login", nil))
		if recorder.Code != http.StatusNoContent {
			t.Fatalf("attempt %d should pass, got %d", i+1, recorder.Code)
		}
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/login", nil))
	if recorder.Code != http.StatusTooManyRequests {
		t.Fatalf("third attempt should be rate limited, got %d", recorder.Code)
	}
}

func TestSameOriginGuard(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/write", SameOriginGuard(), func(c *gin.Context) { c.Status(http.StatusNoContent) })

	same := httptest.NewRequest(http.MethodPost, "http://example.test/write", nil)
	same.Header.Set("Origin", "http://example.test")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, same)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("same-origin request should pass, got %d", recorder.Code)
	}

	cross := httptest.NewRequest(http.MethodPost, "http://example.test/write", nil)
	cross.Header.Set("Origin", "https://attacker.test")
	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, cross)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("cross-origin request should be rejected, got %d", recorder.Code)
	}
}

func TestSessionCookieUsesConfiguredSameSite(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/cookie", func(c *gin.Context) {
		setSessionCookie(c, config.Config{CookieSecure: true, CookieSameSite: "lax"}, "opaque", 3600)
		c.Status(http.StatusNoContent)
	})
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/cookie", nil))
	cookies := recorder.Result().Cookies()
	if len(cookies) != 1 || cookies[0].SameSite != http.SameSiteLaxMode || !cookies[0].Secure || !cookies[0].HttpOnly {
		t.Fatalf("cookie attributes were not applied: %+v", cookies)
	}
}
