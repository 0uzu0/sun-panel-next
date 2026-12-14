package httpapi

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const (
	microAppUploadLimit   = int64(10 << 20)
	microAppRequestLimit  = microAppUploadLimit + (1 << 20)
	microAppExpandedLimit = int64(20 << 20)
	microAppFileLimit     = int64(2 << 20)
	microAppFileCount     = 100
)

var microAppKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{1,79}$`)
var microAppVersionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+([+-][a-zA-Z0-9.-]+)?$`)

type MicroAppHandler struct {
	DB          *gorm.DB
	StorageDir  string
	AssetOrigin string
}
type microAppManifest struct {
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	Version     string   `json:"version"`
	Description string   `json:"description"`
	Permissions []string `json:"permissions"`
}
type microAppOutput struct {
	ID                  uint      `json:"id"`
	Key                 string    `json:"key"`
	Name                string    `json:"name"`
	Version             string    `json:"version"`
	Description         string    `json:"description"`
	SHA256              string    `json:"sha256"`
	Enabled             bool      `json:"enabled"`
	Installed           bool      `json:"installed"`
	InstallationEnabled bool      `json:"installation_enabled"`
	CreatedAt           time.Time `json:"created_at"`
}

func (h *MicroAppHandler) uploadEnabled() bool {
	var setting database.SystemSetting
	return h.DB.Where("`key` = ?", "micro_app_upload_enabled").First(&setting).Error == nil && strings.EqualFold(setting.Value, "true")
}
func (h *MicroAppHandler) AdminList(c *gin.Context) {
	var packages []database.MicroAppPackage
	if err := h.DB.Order("`key` asc, version desc").Find(&packages).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "micro_apps_load_failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": packages})
}
func (h *MicroAppHandler) List(c *gin.Context) {
	var packages []database.MicroAppPackage
	if err := h.DB.Where("enabled = ?", true).Order("`key` asc, version desc").Find(&packages).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "micro_apps_load_failed"})
		return
	}
	out := make([]microAppOutput, 0, len(packages))
	for _, pkg := range packages {
		var installation database.MicroAppInstallation
		err := h.DB.Where("user_id = ? AND package_id = ?", c.GetUint("user_id"), pkg.ID).First(&installation).Error
		out = append(out, microAppOutput{ID: pkg.ID, Key: pkg.Key, Name: pkg.Name, Version: pkg.Version, Description: pkg.Description, SHA256: pkg.SHA256, Enabled: pkg.Enabled, Installed: err == nil, InstallationEnabled: err == nil && installation.Enabled, CreatedAt: pkg.CreatedAt})
	}
	c.JSON(http.StatusOK, gin.H{"data": out})
}
func (h *MicroAppHandler) Install(c *gin.Context) {
	id, ok := parsePositiveID(c.Param("id"))
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_micro_app_id"})
		return
	}
	var pkg database.MicroAppPackage
	if err := h.DB.Where("id = ? AND enabled = ?", id, true).First(&pkg).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "micro_app_not_found"})
		return
	}
	item := database.MicroAppInstallation{UserID: c.GetUint("user_id"), PackageID: pkg.ID, Enabled: true}
	if err := h.DB.Where("user_id = ? AND package_id = ?", item.UserID, item.PackageID).FirstOrCreate(&item).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "micro_app_install_failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}
func (h *MicroAppHandler) Uninstall(c *gin.Context) {
	id, ok := parsePositiveID(c.Param("id"))
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_micro_app_id"})
		return
	}
	result := h.DB.Where("user_id = ? AND package_id = ?", c.GetUint("user_id"), id).Delete(&database.MicroAppInstallation{})
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "micro_app_uninstall_failed"})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "micro_app_not_installed"})
		return
	}
	c.Status(http.StatusNoContent)
}

type microAppInstallationInput struct {
	Enabled *bool `json:"enabled"`
}

func (h *MicroAppHandler) UpdateInstallation(c *gin.Context) {
	id, ok := parsePositiveID(c.Param("id"))
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_micro_app_id"})
		return
	}
	var input microAppInstallationInput
	if err := c.ShouldBindJSON(&input); err != nil || input.Enabled == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
		return
	}
	var installation database.MicroAppInstallation
	if err := h.DB.Where("user_id = ? AND package_id = ?", c.GetUint("user_id"), id).First(&installation).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "micro_app_not_installed"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "micro_app_update_failed"})
		return
	}
	// Update the loaded row: MySQL reports RowsAffected 0 when the value is unchanged.
	if err := h.DB.Model(&installation).Update("enabled", *input.Enabled).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "micro_app_update_failed"})
		return
	}
	c.Status(http.StatusNoContent)
}
func (h *MicroAppHandler) Upload(c *gin.Context) {
	if !h.uploadEnabled() {
		c.JSON(http.StatusForbidden, gin.H{"error": "micro_app_upload_disabled"})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, microAppRequestLimit)
	fileHeader, err := c.FormFile("package")
	if err != nil || fileHeader.Size <= 0 || fileHeader.Size > microAppUploadLimit {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_package_upload"})
		return
	}
	if strings.ToLower(filepath.Ext(fileHeader.Filename)) != ".zip" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "package_must_be_zip"})
		return
	}
	file, err := fileHeader.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "package_open_failed"})
		return
	}
	defer file.Close()
	magic := make([]byte, 4)
	if _, err := io.ReadFull(file, magic); err != nil || (!bytes.Equal(magic, []byte{'P', 'K', 3, 4}) && !bytes.Equal(magic, []byte{'P', 'K', 5, 6}) && !bytes.Equal(magic, []byte{'P', 'K', 7, 8})) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_zip_mime"})
		return
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "package_open_failed"})
		return
	}
	manifest, hash, stage, err := h.extractPackage(file, fileHeader)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_micro_app_package", "message": err.Error()})
		return
	}
	defer os.RemoveAll(stage)
	if !microAppKeyPattern.MatchString(manifest.Key) || !microAppVersionPattern.MatchString(manifest.Version) || strings.TrimSpace(manifest.Name) == "" || len([]rune(manifest.Name)) > 120 || len([]rune(manifest.Description)) > 500 || len(manifest.Permissions) > 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_micro_app_manifest"})
		return
	}
	var existing int64
	if err := h.DB.Model(&database.MicroAppPackage{}).Where("`key` = ? AND version = ?", manifest.Key, manifest.Version).Count(&existing).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "micro_app_check_failed"})
		return
	}
	if existing > 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "micro_app_version_exists"})
		return
	}
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "storage_initialization_failed"})
		return
	}
	target := filepath.Join(h.StorageDir, hex.EncodeToString(random))
	if err := os.MkdirAll(h.StorageDir, 0o750); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "storage_initialization_failed"})
		return
	}
	if err := os.Rename(stage, target); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "package_storage_failed"})
		return
	}
	pkg := database.MicroAppPackage{Key: manifest.Key, Name: manifest.Name, Version: manifest.Version, Description: manifest.Description, StoragePath: target, SHA256: hash, Enabled: true, UploadedBy: c.GetUint("user_id")}
	if err := h.DB.Create(&pkg).Error; err != nil {
		_ = os.RemoveAll(target)
		c.JSON(http.StatusConflict, gin.H{"error": "micro_app_save_failed"})
		return
	}
	RecordAudit(h.DB, c, "micro_app.upload", manifest.Key+"@"+manifest.Version)
	c.JSON(http.StatusCreated, gin.H{"data": pkg})
}
func (h *MicroAppHandler) extractPackage(file multipart.File, header *multipart.FileHeader) (microAppManifest, string, string, error) {
	var manifest microAppManifest
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return manifest, "", "", err
	}
	zipReader, err := zip.NewReader(file, header.Size)
	if err != nil {
		return manifest, "", "", errors.New("invalid zip archive")
	}
	if err := os.MkdirAll(h.StorageDir, 0o750); err != nil {
		return manifest, "", "", err
	}
	stage, err := os.MkdirTemp(h.StorageDir, ".staging-")
	if err != nil {
		return manifest, "", "", err
	}
	cleanup := func(e error) (microAppManifest, string, string, error) {
		_ = os.RemoveAll(stage)
		return manifest, "", "", e
	}
	if len(zipReader.File) == 0 || len(zipReader.File) > microAppFileCount {
		return cleanup(errors.New("invalid package file count"))
	}
	archiveHash := sha256.New()
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return cleanup(err)
	}
	if _, err := io.Copy(archiveHash, io.LimitReader(file, microAppUploadLimit+1)); err != nil {
		return cleanup(err)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return cleanup(err)
	}
	var total int64
	hasIndex, hasManifest := false, false
	for _, entry := range zipReader.File {
		name := entry.Name
		isDir := entry.FileInfo().IsDir()
		checkName := strings.TrimSuffix(name, "/")
		if name == "" || strings.Contains(name, "\\") || strings.HasPrefix(name, "/") || path.Clean(checkName) != checkName || checkName == "." || strings.HasPrefix(checkName, "../") || strings.Contains(checkName, "/../") {
			return cleanup(errors.New("unsafe package path"))
		}
		if entry.FileInfo().Mode()&os.ModeSymlink != 0 {
			return cleanup(errors.New("symbolic links are not allowed"))
		}
		if isDir {
			continue
		}
		ext := strings.ToLower(filepath.Ext(name))
		allowed := map[string]bool{".html": true, ".css": true, ".js": true, ".json": true, ".png": true, ".jpg": true, ".jpeg": true, ".webp": true, ".woff2": true, ".ico": true, ".txt": true}
		if !allowed[ext] {
			return cleanup(errors.New("unsupported package file type"))
		}
		if entry.UncompressedSize64 > uint64(microAppFileLimit) {
			return cleanup(errors.New("package file too large"))
		}
		total += int64(entry.UncompressedSize64)
		if total > microAppExpandedLimit {
			return cleanup(errors.New("expanded package too large"))
		}
		in, err := entry.Open()
		if err != nil {
			return cleanup(err)
		}
		rel := filepath.FromSlash(name)
		dest := filepath.Join(stage, rel)
		if err := os.MkdirAll(filepath.Dir(dest), 0o750); err != nil {
			in.Close()
			return cleanup(err)
		}
		out, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
		if err != nil {
			in.Close()
			return cleanup(err)
		}
		written, copyErr := io.Copy(out, io.LimitReader(in, microAppFileLimit+1))
		in.Close()
		closeErr := out.Close()
		if copyErr != nil || closeErr != nil || written > microAppFileLimit {
			return cleanup(errors.New("package extraction failed"))
		}
		if name == "index.html" {
			hasIndex = true
		}
		if name == "manifest.json" {
			hasManifest = true
			data, readErr := os.ReadFile(dest)
			if readErr != nil {
				return cleanup(readErr)
			}
			if err := json.Unmarshal(data, &manifest); err != nil {
				return cleanup(errors.New("invalid manifest json"))
			}
		}
	}
	if !hasIndex || !hasManifest {
		return cleanup(errors.New("index.html and manifest.json are required"))
	}
	return manifest, hex.EncodeToString(archiveHash.Sum(nil)), stage, nil
}
func (h *MicroAppHandler) Delete(c *gin.Context) {
	id, ok := parsePositiveID(c.Param("id"))
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_micro_app_id"})
		return
	}
	var pkg database.MicroAppPackage
	if err := h.DB.First(&pkg, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "micro_app_not_found"})
		return
	}
	var installed int64
	if err := h.DB.Model(&database.MicroAppInstallation{}).Where("package_id=?", id).Count(&installed).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "micro_app_delete_failed"})
		return
	}
	if installed > 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "micro_app_still_installed"})
		return
	}
	if err := h.DB.Delete(&pkg).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "micro_app_delete_failed"})
		return
	}
	_ = os.RemoveAll(pkg.StoragePath)
	RecordAudit(h.DB, c, "micro_app.delete", pkg.Key+"@"+pkg.Version)
	c.Status(http.StatusNoContent)
}
func (h *MicroAppHandler) ServeContent(c *gin.Context) {
	id, ok := parsePositiveID(c.Param("id"))
	if !ok {
		c.Status(http.StatusNotFound)
		return
	}
	var pkg database.MicroAppPackage
	if err := h.DB.Where("id=? AND enabled=?", id, true).First(&pkg).Error; err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	var install database.MicroAppInstallation
	if err := h.DB.Where("user_id=? AND package_id=? AND enabled=?", c.GetUint("user_id"), id, true).First(&install).Error; err != nil {
		c.Status(http.StatusForbidden)
		return
	}
	relative := strings.TrimPrefix(c.Param("filepath"), "/")
	if relative == "" {
		relative = "index.html"
	}
	clean := path.Clean(relative)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
		c.Status(http.StatusNotFound)
		return
	}
	root, err := filepath.EvalSymlinks(pkg.StoragePath)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	target, err := filepath.EvalSymlinks(filepath.Join(root, filepath.FromSlash(clean)))
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		c.Status(http.StatusNotFound)
		return
	}
	file, err := os.Open(target)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		c.Status(http.StatusNotFound)
		return
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Referrer-Policy", "no-referrer")
	origin := strings.TrimRight(h.AssetOrigin, "/")
	if origin == "" {
		origin = "http://localhost:3002"
	}
	c.Header("Content-Security-Policy", "sandbox allow-scripts; default-src 'none'; script-src 'unsafe-inline' "+origin+"; style-src 'unsafe-inline' "+origin+"; img-src data: "+origin+"; font-src data: "+origin+"; connect-src 'none'; form-action 'none'; base-uri 'none'; object-src 'none'; frame-src 'none'; frame-ancestors 'self'")
	c.Header("Cache-Control", "private, no-store")
	http.ServeContent(c.Writer, c.Request, filepath.Base(target), info.ModTime(), file)
}
func parsePositiveID(value string) (uint, bool) {
	id, err := strconv.ParseUint(value, 10, 64)
	return uint(id), err == nil && id > 0
}

type microAppPackageInput struct {
	Enabled *bool `json:"enabled"`
}

func (h *MicroAppHandler) UpdatePackage(c *gin.Context) {
	id, ok := parsePositiveID(c.Param("id"))
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_micro_app_id"})
		return
	}
	var input microAppPackageInput
	if err := c.ShouldBindJSON(&input); err != nil || input.Enabled == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
		return
	}
	var pkg database.MicroAppPackage
	if err := h.DB.First(&pkg, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "micro_app_not_found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "micro_app_update_failed"})
		return
	}
	if err := h.DB.Model(&pkg).Update("enabled", *input.Enabled).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "micro_app_update_failed"})
		return
	}
	state := "disabled"
	if *input.Enabled {
		state = "enabled"
	}
	RecordAudit(h.DB, c, "micro_app.status.update", strconv.FormatUint(uint64(id), 10)+":"+state)
	c.Status(http.StatusNoContent)
}
