package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"github.com/0uzu0/sun-panel-next/backend/internal/security"
	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/argon2"
	"gorm.io/gorm"
)

const (
	shareScopeGroup = "group"
	shareScopeCard  = "card"

	sharePasswordMinLength = 8
	sharePasswordMaxLength = 128
	// shareMaxExpiryHours bounds how far in the future a link may expire (one
	// year). 0 means "never expires".
	shareMaxExpiryHours = 8760

	// sharePasswordAttemptLimit is the number of wrong passwords tolerated per
	// (client IP, token) inside sharePasswordAttemptWindow. The next request is
	// refused outright, even if its password is correct, so a locked-out client
	// cannot keep guessing.
	sharePasswordAttemptLimit  = 5
	sharePasswordAttemptWindow = 15 * time.Minute
	// shareAttemptSweepThreshold bounds the in-memory limiter map. As in
	// LoginRateLimit, the sweep is itself rate limited so a distributed source
	// cannot make every request scan the map while holding the mutex.
	shareAttemptSweepThreshold = 4096
)

// ShareHandler owns the authenticated management API for share links plus the
// public read endpoint. The zero value is usable apart from DB, so both
// NewShareHandler(db) and &ShareHandler{DB: db} work; use a single instance per
// router, because the password limiter is kept in the handler.
type ShareHandler struct {
	DB *gorm.DB

	mu        sync.Mutex
	attempts  map[string]shareAttempt
	lastSweep time.Time
}

func NewShareHandler(db *gorm.DB) *ShareHandler { return &ShareHandler{DB: db} }

type shareCreateInput struct {
	Scope          string `json:"scope"`
	TargetID       uint   `json:"target_id"`
	Password       string `json:"password"`
	ExpiresInHours int    `json:"expires_in_hours"`
}

// shareLinkView is the management representation of a link. It is built by hand
// rather than by serialising database.ShareLink so the password hash can never
// leak through a handler response.
func shareLinkView(link database.ShareLink) gin.H {
	view := gin.H{
		"id":           link.ID,
		"token":        link.Token,
		"url":          "/share/" + link.Token,
		"scope":        link.Scope,
		"target_id":    link.TargetID,
		"has_password": link.PasswordHash != "",
		"created_at":   link.CreatedAt.UTC(),
	}
	if link.ExpiresAt != nil {
		view["expires_at"] = link.ExpiresAt.UTC()
	} else {
		view["expires_at"] = nil
	}
	return view
}

// Create mints a share link for a group or a card owned by the caller.
func (h *ShareHandler) Create(c *gin.Context) {
	var in shareCreateInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
		return
	}
	uid := c.GetUint("user_id")
	scope := strings.ToLower(strings.TrimSpace(in.Scope))
	if scope != shareScopeGroup && scope != shareScopeCard {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_scope"})
		return
	}
	if in.TargetID == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "target_not_found"})
		return
	}
	// Ownership is checked against the caller, so a user can never share
	// somebody else's group or card by guessing its id.
	switch scope {
	case shareScopeGroup:
		var group database.DashboardGroup
		if err := h.DB.Where("id = ? AND user_id = ?", in.TargetID, uid).First(&group).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				c.JSON(http.StatusNotFound, gin.H{"error": "target_not_found"})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": "share_create_failed"})
			return
		}
	case shareScopeCard:
		var card database.DashboardCard
		if err := h.DB.Where("id = ? AND user_id = ?", in.TargetID, uid).First(&card).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				c.JSON(http.StatusNotFound, gin.H{"error": "target_not_found"})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": "share_create_failed"})
			return
		}
	}
	if !shareValidPassword(in.Password) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_password"})
		return
	}
	if in.ExpiresInHours < 0 || in.ExpiresInHours > shareMaxExpiryHours {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_expires_in_hours"})
		return
	}
	link := database.ShareLink{Scope: scope, TargetID: in.TargetID, CreatedBy: uid}
	token, _, err := security.NewSessionToken()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "share_create_failed"})
		return
	}
	link.Token = token
	if in.Password != "" {
		hash, err := shareHashPassword(in.Password)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "share_create_failed"})
			return
		}
		link.PasswordHash = hash
	}
	if in.ExpiresInHours > 0 {
		expiresAt := time.Now().UTC().Add(time.Duration(in.ExpiresInHours) * time.Hour)
		link.ExpiresAt = &expiresAt
	}
	if err := h.DB.Create(&link).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "share_create_failed"})
		return
	}
	c.JSON(http.StatusCreated, shareLinkView(link))
}

// List returns the caller's links, newest first.
func (h *ShareHandler) List(c *gin.Context) {
	var links []database.ShareLink
	if err := h.DB.Where("created_by = ?", c.GetUint("user_id")).Order("created_at desc, id desc").Find(&links).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "share_list_failed"})
		return
	}
	items := make([]gin.H, 0, len(links))
	for _, link := range links {
		items = append(items, shareLinkView(link))
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// Delete revokes a link. Only its creator may delete it.
func (h *ShareHandler) Delete(c *gin.Context) {
	uid := c.GetUint("user_id")
	var link database.ShareLink
	err := h.DB.Where("id = ?", c.Param("shareId")).First(&link).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "share_not_found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "share_delete_failed"})
		return
	}
	if link.CreatedBy != uid {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}
	if err := h.DB.Delete(&link).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "share_delete_failed"})
		return
	}
	c.Status(http.StatusNoContent)
}

// Public serves a share link. It is the only unauthenticated route here: the
// token is the grant, and the optional password is checked against the same
// per-(IP, token) limiter that protects the login form.
func (h *ShareHandler) Public(c *gin.Context) {
	var link database.ShareLink
	err := h.DB.Where("token = ?", c.Param("token")).First(&link).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "share not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "share_load_failed"})
		return
	}
	if link.ExpiresAt != nil && !link.ExpiresAt.After(time.Now().UTC()) {
		c.JSON(http.StatusGone, gin.H{"error": "share expired"})
		return
	}
	if link.PasswordHash != "" {
		key := c.ClientIP() + "|" + link.Token
		if h.passwordLocked(key) {
			c.JSON(http.StatusTooManyRequests, gin.H{"error": "too many password attempts"})
			return
		}
		password := c.Query("password")
		if password == "" {
			password = c.GetHeader("X-Share-Password")
		}
		if password == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "password required"})
			return
		}
		if !security.VerifyPassword(link.PasswordHash, password) {
			h.recordPasswordFailure(key)
			c.JSON(http.StatusUnauthorized, gin.H{"error": "password incorrect"})
			return
		}
		h.clearPasswordFailures(key)
	}
	switch link.Scope {
	case shareScopeGroup:
		h.publicGroup(c, link)
	case shareScopeCard:
		h.publicCard(c, link)
	default:
		c.JSON(http.StatusNotFound, gin.H{"error": "share not found"})
	}
}

func (h *ShareHandler) publicGroup(c *gin.Context, link database.ShareLink) {
	var group database.DashboardGroup
	err := h.DB.Where("id = ? AND user_id = ?", link.TargetID, link.CreatedBy).First(&group).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		// The group was deleted after the link was minted.
		c.JSON(http.StatusNotFound, gin.H{"error": "share not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "share_load_failed"})
		return
	}
	// The link is an explicit grant for the whole group, so every card in it is
	// returned regardless of DashboardCard.IsPublic. IsPublic only governs the
	// anonymous site-wide /public/dashboard listing.
	var cards []database.DashboardCard
	if err := h.DB.Where("group_id = ? AND user_id = ?", group.ID, group.UserID).Order("sort_order asc, id asc").Find(&cards).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "share_load_failed"})
		return
	}
	out := make([]gin.H, 0, len(cards))
	for _, card := range cards {
		out = append(out, shareCardView(card))
	}
	c.JSON(http.StatusOK, gin.H{
		"scope": "group",
		"group": gin.H{"title": strings.TrimSpace(group.Title)},
		"cards": out,
	})
}

func (h *ShareHandler) publicCard(c *gin.Context, link database.ShareLink) {
	var card database.DashboardCard
	err := h.DB.Where("id = ? AND user_id = ?", link.TargetID, link.CreatedBy).First(&card).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "share not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "share_load_failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"scope": "card", "card": shareCardView(card)})
}

// shareCardView is the public shape of a card. Description and Note are
// deliberately absent: Note is login-only, and a shared view exposes only what
// is needed to render a link. URLs are trimmed exactly like dashboard.go does
// before storing them; url_lan/url_wan stay available so the frontend can pick
// the reachable address, as it does for the signed-in dashboard.
func shareCardView(card database.DashboardCard) gin.H {
	return gin.H{
		"title":   strings.TrimSpace(card.Title),
		"url":     strings.TrimSpace(card.URL),
		"url_lan": strings.TrimSpace(card.URLLan),
		"url_wan": strings.TrimSpace(card.URLWan),
		"icon":    card.Icon,
		"size":    card.Size,
		"kind":    card.Kind,
	}
}

func shareValidPassword(password string) bool {
	if password == "" {
		return true
	}
	length := utf8.RuneCountInString(password)
	return length >= sharePasswordMinLength && length <= sharePasswordMaxLength
}

// shareHashPassword produces the same argon2id encoding as
// security.HashPassword, but without its 12-byte minimum: share passwords are
// allowed to be 8 characters. security.VerifyPassword accepts the result, so
// there is exactly one verification path.
func shareHashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	hash := argon2.IDKey([]byte(password), salt, 3, 64*1024, 2, 32)
	return "$argon2id$v=19$m=65536,t=3,p=2$" + hex.EncodeToString(salt) + "$" + hex.EncodeToString(hash), nil
}

type shareAttempt struct {
	started time.Time
	count   int
}

// passwordLocked reports whether key has already exhausted its attempts inside
// the current window.
func (h *ShareHandler) passwordLocked(key string) bool {
	now := time.Now()
	h.mu.Lock()
	defer h.mu.Unlock()
	entry, ok := h.attempts[key]
	if !ok || now.Sub(entry.started) >= sharePasswordAttemptWindow {
		return false
	}
	return entry.count >= sharePasswordAttemptLimit
}

func (h *ShareHandler) recordPasswordFailure(key string) {
	now := time.Now()
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.attempts == nil {
		h.attempts = make(map[string]shareAttempt)
	}
	entry := h.attempts[key]
	if entry.started.IsZero() || now.Sub(entry.started) >= sharePasswordAttemptWindow {
		entry = shareAttempt{started: now}
	}
	entry.count++
	h.attempts[key] = entry
	h.sweepAttemptsLocked(now)
}

func (h *ShareHandler) clearPasswordFailures(key string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.attempts, key)
}

func (h *ShareHandler) sweepAttemptsLocked(now time.Time) {
	if len(h.attempts) <= shareAttemptSweepThreshold || now.Sub(h.lastSweep) < time.Minute {
		return
	}
	h.lastSweep = now
	for key, entry := range h.attempts {
		if now.Sub(entry.started) >= sharePasswordAttemptWindow {
			delete(h.attempts, key)
		}
	}
	if len(h.attempts) <= shareAttemptSweepThreshold {
		return
	}
	var oldestKey string
	var oldest time.Time
	for key, entry := range h.attempts {
		if oldestKey == "" || entry.started.Before(oldest) {
			oldestKey, oldest = key, entry.started
		}
	}
	if oldestKey != "" {
		delete(h.attempts, oldestKey)
	}
}
