package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const (
	// wallpaperMaxBytes bounds one wallpaper upload. Wallpapers are displayed
	// full screen, so the limit is far larger than an icon but still bounded.
	wallpaperMaxBytes     = int64(8 << 20)
	wallpaperRequestLimit = wallpaperMaxBytes + (1 << 20)

	wallpaperURLPrefix       = "/api/v1/uploads/wallpapers/"
	wallpaperTooLargeMessage = "wallpaper must be 8MB or smaller"
)

// wallpaperNamePattern is the only shape accepted for a stored wallpaper: a
// sha256 hex digest plus one of the raster extensions we detect.
var wallpaperNamePattern = regexp.MustCompile(`^[a-f0-9]{64}\.(png|jpg|jpeg|webp)$`)

// WallpaperHandler stores uploaded wallpapers as content addressed files. The
// filesystem is the whole index: a name is only accepted when it matches the
// content hash shape, so no request can reach outside StorageDir.
type WallpaperHandler struct {
	DB         *gorm.DB
	StorageDir string
}

type wallpaperItem struct {
	Name      string    `json:"name"`
	URL       string    `json:"url"`
	Size      int64     `json:"size"`
	CreatedAt time.Time `json:"created_at"`
}

// Upload stores one wallpaper. The image type is decided by magic bytes only;
// only passive raster formats are accepted (no SVG, GIF, or ICO).
func (h *WallpaperHandler) Upload(c *gin.Context) {
	if h.StorageDir == "" {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "wallpaper_storage_unavailable"})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, wallpaperRequestLimit)
	header, err := c.FormFile("file")
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "wallpaper_too_large", "message": wallpaperTooLargeMessage})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_wallpaper_upload", "message": "multipart field file is required"})
		return
	}
	if header.Size > wallpaperMaxBytes {
		c.JSON(http.StatusBadRequest, gin.H{"error": "wallpaper_too_large", "message": wallpaperTooLargeMessage})
		return
	}
	file, err := header.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_wallpaper_upload"})
		return
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, wallpaperMaxBytes+1))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_wallpaper_upload"})
		return
	}
	if int64(len(data)) > wallpaperMaxBytes {
		c.JSON(http.StatusBadRequest, gin.H{"error": "wallpaper_too_large", "message": wallpaperTooLargeMessage})
		return
	}
	if len(data) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_wallpaper_upload", "message": "wallpaper file is empty"})
		return
	}
	if looksLikeSVG(data) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "unsupported_wallpaper_type", "message": "wallpaper must be a png, jpeg, or webp image"})
		return
	}
	ext, _, ok := detectIconKind(data)
	if !ok || (ext != "png" && ext != "jpg" && ext != "jpeg" && ext != "webp") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "unsupported_wallpaper_type", "message": "wallpaper must be a png, jpeg, or webp image"})
		return
	}
	sum := sha256.Sum256(data)
	name := hex.EncodeToString(sum[:]) + "." + ext
	if err := os.MkdirAll(h.StorageDir, 0o755); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "wallpaper_storage_failed"})
		return
	}
	path := filepath.Join(h.StorageDir, name)
	if _, statErr := os.Stat(path); statErr != nil {
		if writeErr := os.WriteFile(path, data, 0o644); writeErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "wallpaper_storage_failed"})
			return
		}
	}
	if h.DB != nil && !auditOK(c, h.DB, "system.wallpaper.upload", name) {
		return
	}
	c.JSON(http.StatusCreated, wallpaperItem{
		Name: name, URL: wallpaperURLPrefix + name, Size: int64(len(data)), CreatedAt: time.Now().UTC(),
	})
}

// List returns every stored wallpaper, newest first.
func (h *WallpaperHandler) List(c *gin.Context) {
	items := []wallpaperItem{}
	if h.StorageDir == "" {
		c.JSON(http.StatusOK, gin.H{"items": items})
		return
	}
	entries, err := os.ReadDir(h.StorageDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "wallpaper_list_failed"})
		return
	}
	for _, entry := range entries {
		if entry.IsDir() || !wallpaperNamePattern.MatchString(entry.Name()) {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			continue
		}
		items = append(items, wallpaperItem{
			Name: entry.Name(), URL: wallpaperURLPrefix + entry.Name(),
			Size: info.Size(), CreatedAt: info.ModTime().UTC(),
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt.After(items[j].CreatedAt) })
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// Delete removes one stored wallpaper by name.
func (h *WallpaperHandler) Delete(c *gin.Context) {
	name := c.Param("name")
	if !wallpaperNamePattern.MatchString(name) || h.StorageDir == "" {
		c.JSON(http.StatusNotFound, gin.H{"error": "wallpaper_not_found"})
		return
	}
	if err := os.Remove(filepath.Join(h.StorageDir, name)); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			c.JSON(http.StatusNotFound, gin.H{"error": "wallpaper_not_found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "wallpaper_delete_failed"})
		return
	}
	if h.DB != nil && !auditOK(c, h.DB, "system.wallpaper.delete", name) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": 1})
}

// Serve streams a stored wallpaper. The route is public because the login page
// renders the wallpaper before a session exists.
func (h *WallpaperHandler) Serve(c *gin.Context) {
	name := c.Param("name")
	if !wallpaperNamePattern.MatchString(name) || h.StorageDir == "" {
		c.Status(http.StatusNotFound)
		return
	}
	path := filepath.Join(h.StorageDir, name)
	if info, err := os.Stat(path); err != nil || info.IsDir() {
		c.Status(http.StatusNotFound)
		return
	}
	ext := strings.TrimPrefix(filepath.Ext(name), ".")
	contentType := "image/jpeg"
	switch ext {
	case "png":
		contentType = "image/png"
	case "webp":
		contentType = "image/webp"
	}
	c.Header("Content-Type", contentType)
	c.Header("Cache-Control", "public, max-age=31536000, immutable")
	c.Header("X-Content-Type-Options", "nosniff")
	c.File(path)
}
