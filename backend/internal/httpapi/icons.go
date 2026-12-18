package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const (
	// iconMaxBytes bounds a single stored icon. Icons are small by nature and a
	// tight bound keeps the shared library cheap to back up and to serve.
	iconMaxBytes = int64(512 << 10)
	// iconRequestLimit leaves room for the multipart envelope so an oversized
	// file is rejected by the explicit size check with a helpful message rather
	// than by the body reader.
	iconRequestLimit = iconMaxBytes + (1 << 20)

	iconDefaultPage    = 1
	iconDefaultPerPage = 60
	iconMaxPerPage     = 200
	iconMaxPage        = 100000
	iconMaxDeleteCount = 200
	iconMaxNameRunes   = 120

	iconURLPrefix         = "/api/v1/uploads/icons/"
	iconTooLargeMessage   = "icon must be 512KB or smaller"
	iconSVGInvalidMessage = "svg icon is malformed or contains active content"
	iconForeignMessage    = "icon belongs to another user"
)

var (
	// iconNamePattern is the only shape ever accepted for a stored file name:
	// a sha256 hex digest plus one of the raster extensions we detect or svg.
	iconNamePattern = regexp.MustCompile(`^[a-f0-9]{64}\.(png|jpg|jpeg|webp|gif|ico|svg)$`)
	iconHashPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)
)

// IconHandler serves the shared icon library. The database row is the index and
// the single source of truth; the bytes are content addressed files under
// StorageDir, so a client can only ever name a file the index already knows.
type IconHandler struct {
	DB         *gorm.DB
	StorageDir string
}

type iconUploadResponse struct {
	Hash string `json:"hash"`
	URL  string `json:"url"`
	Name string `json:"name"`
	Size int64  `json:"size"`
}

type iconListItem struct {
	Hash      string    `json:"hash"`
	URL       string    `json:"url"`
	Name      string    `json:"name"`
	Size      int64     `json:"size"`
	MimeType  string    `json:"mime_type"`
	CreatedAt time.Time `json:"created_at"`
}

type iconDeleteInput struct {
	Hashes []string `json:"hashes"`
}

// Upload stores one icon. The image type is decided by magic bytes only, never
// by the client supplied name or content type. SVG is accepted only when it
// parses cleanly and carries no script, event handler or external reference,
// and it is served with a restrictive Content-Security-Policy header because
// the same URL can be opened as a document.
func (h *IconHandler) Upload(c *gin.Context) {
	if h.DB == nil || h.StorageDir == "" {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "icon_storage_unavailable"})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, iconRequestLimit)
	header, err := c.FormFile("file")
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "icon_too_large", "message": iconTooLargeMessage})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_icon_upload", "message": "multipart field file is required"})
		return
	}
	if header.Size > iconMaxBytes {
		c.JSON(http.StatusBadRequest, gin.H{"error": "icon_too_large", "message": iconTooLargeMessage})
		return
	}
	file, err := header.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_icon_upload"})
		return
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, iconMaxBytes+1))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_icon_upload"})
		return
	}
	if int64(len(data)) > iconMaxBytes {
		c.JSON(http.StatusBadRequest, gin.H{"error": "icon_too_large", "message": iconTooLargeMessage})
		return
	}
	if len(data) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_icon_upload", "message": "icon file is empty"})
		return
	}
	response, created, failure := h.storeIcon(c, data, header.Filename, "icon.upload")
	if failure != nil {
		writeIconStoreFailure(c, failure)
		return
	}
	if created {
		c.JSON(http.StatusCreated, response)
		return
	}
	c.JSON(http.StatusOK, response)
}

type iconStoreFailure struct {
	status  int
	code    string
	message string
}

// writeIconStoreFailure writes the failure response unless the failure was
// already answered (the audit helper does that on its own).
func writeIconStoreFailure(c *gin.Context, failure *iconStoreFailure) {
	if failure == nil || failure.status == 0 {
		return
	}
	body := gin.H{"error": failure.code}
	if failure.message != "" {
		body["message"] = failure.message
	}
	c.JSON(failure.status, body)
}

// storeIcon validates bytes and persists them into the shared icon library.
// Upload and Fetch share it so both paths enforce the same type, size, SVG,
// dedupe and audit rules.
func (h *IconHandler) storeIcon(c *gin.Context, data []byte, rawName, auditAction string) (iconUploadResponse, bool, *iconStoreFailure) {
	if h.DB == nil || h.StorageDir == "" {
		return iconUploadResponse{}, false, &iconStoreFailure{status: http.StatusInternalServerError, code: "icon_storage_unavailable"}
	}
	var ext, mimeType string
	if looksLikeSVG(data) {
		if err := validateIconSVG(data); err != nil {
			return iconUploadResponse{}, false, &iconStoreFailure{status: http.StatusBadRequest, code: "svg_invalid", message: iconSVGInvalidMessage}
		}
		ext, mimeType = "svg", "image/svg+xml"
	} else {
		var ok bool
		ext, mimeType, ok = detectIconKind(data)
		if !ok {
			return iconUploadResponse{}, false, &iconStoreFailure{
				status: http.StatusBadRequest, code: "unsupported_icon_type",
				message: "icon must be a png, jpeg, webp, gif, ico, or svg image",
			}
		}
	}
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])

	var existing database.IconAsset
	switch err := h.DB.Where("hash = ?", hash).First(&existing).Error; {
	case err == nil:
		// Same bytes were uploaded before: nothing to write, just hand back the
		// canonical URL. Repair a row whose file went missing on disk.
		if _, statErr := os.Stat(h.iconPath(existing)); statErr != nil {
			if writeErr := h.writeIconFile(existing, data); writeErr != nil {
				return iconUploadResponse{}, false, &iconStoreFailure{status: http.StatusInternalServerError, code: "icon_storage_failed"}
			}
		}
		return iconUploadResponse{
			Hash: existing.Hash, URL: iconAssetURL(existing.Hash, existing.Ext),
			Name: existing.Name, Size: existing.Size,
		}, false, nil
	case !errors.Is(err, gorm.ErrRecordNotFound):
		return iconUploadResponse{}, false, &iconStoreFailure{status: http.StatusInternalServerError, code: "icon_save_failed"}
	}

	asset := database.IconAsset{
		Hash: hash, Ext: ext, Name: sanitizeIconName(rawName, hash+"."+ext),
		Size: int64(len(data)), MimeType: mimeType,
		CreatedBy: c.GetUint("user_id"), CreatedAt: time.Now().UTC(),
	}
	if err := h.writeIconFile(asset, data); err != nil {
		return iconUploadResponse{}, false, &iconStoreFailure{status: http.StatusInternalServerError, code: "icon_storage_failed"}
	}
	if err := h.DB.Create(&asset).Error; err != nil {
		// A concurrent upload can win the unique hash index between the lookup
		// above and this insert; in that case the stored bytes are still valid.
		var raced database.IconAsset
		if findErr := h.DB.Where("hash = ?", hash).First(&raced).Error; findErr == nil {
			return iconUploadResponse{
				Hash: raced.Hash, URL: iconAssetURL(raced.Hash, raced.Ext),
				Name: raced.Name, Size: raced.Size,
			}, false, nil
		}
		_ = os.Remove(h.iconPath(asset))
		return iconUploadResponse{}, false, &iconStoreFailure{status: http.StatusInternalServerError, code: "icon_save_failed"}
	}
	if !auditOK(c, h.DB, auditAction, hash) {
		return iconUploadResponse{}, false, &iconStoreFailure{status: 0}
	}
	return iconUploadResponse{
		Hash: asset.Hash, URL: iconAssetURL(asset.Hash, asset.Ext),
		Name: asset.Name, Size: asset.Size,
	}, true, nil
}

// Serve streams a stored icon. The route is public (icons are referenced by the
// public dashboard) and the name is only ever resolved through the index, so a
// traversing or unknown name cannot reach the filesystem.
func (h *IconHandler) Serve(c *gin.Context) {
	name := c.Param("name")
	if !iconNamePattern.MatchString(name) || h.DB == nil || h.StorageDir == "" {
		c.Status(http.StatusNotFound)
		return
	}
	dot := strings.LastIndexByte(name, '.')
	hash, ext := name[:dot], name[dot+1:]
	if ext == "jpeg" {
		ext = "jpg"
	}
	var asset database.IconAsset
	if err := h.DB.Where("hash = ? AND ext = ?", hash, ext).First(&asset).Error; err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	file, err := os.Open(h.iconPath(asset))
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		c.Status(http.StatusNotFound)
		return
	}
	etag := `"` + asset.Hash + `"`
	c.Header("Content-Type", asset.MimeType)
	c.Header("X-Content-Type-Options", "nosniff")
	if asset.MimeType == "image/svg+xml" {
		// An SVG URL can be opened as a document: keep it script-free there.
		c.Header("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	}
	c.Header("Content-Disposition", "inline")
	c.Header("Cache-Control", "public, max-age=31536000, immutable")
	c.Header("ETag", etag)
	if iconETagMatches(c.GetHeader("If-None-Match"), etag) {
		c.Status(http.StatusNotModified)
		return
	}
	http.ServeContent(c.Writer, c.Request, asset.Hash+"."+asset.Ext, info.ModTime(), file)
}

// List pages the library newest first and filters by a case-insensitive name
// substring, so the picker can search a growing library without loading it all.
func (h *IconHandler) List(c *gin.Context) {
	if h.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "icon_list_failed"})
		return
	}
	page, pageSize := iconPagination(c)
	filter := strings.TrimSpace(c.Query("q"))
	build := func() *gorm.DB {
		query := h.DB.Model(&database.IconAsset{})
		if filter != "" {
			query = query.Where("LOWER(name) LIKE ? ESCAPE '!'", "%"+escapeIconLike(strings.ToLower(filter))+"%")
		}
		return query
	}
	var total int64
	if err := build().Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "icon_list_failed"})
		return
	}
	var assets []database.IconAsset
	offset := int64(page-1) * int64(pageSize)
	if err := build().Order("created_at desc, id desc").Offset(int(offset)).Limit(pageSize).Find(&assets).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "icon_list_failed"})
		return
	}
	items := make([]iconListItem, 0, len(assets))
	for _, asset := range assets {
		items = append(items, iconListItem{
			Hash: asset.Hash, URL: iconAssetURL(asset.Hash, asset.Ext), Name: asset.Name,
			Size: asset.Size, MimeType: asset.MimeType, CreatedAt: asset.CreatedAt,
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "page": page, "page_size": pageSize})
}

// Delete removes icons by hash. A user may only delete what they uploaded; the
// settings.write (or system.admin) permission lifts that restriction. The whole
// request is all-or-nothing: one foreign hash rejects the batch untouched.
func (h *IconHandler) Delete(c *gin.Context) {
	if h.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "icon_delete_failed"})
		return
	}
	var input iconDeleteInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
		return
	}
	hashes, ok := normalizeIconHashes(input.Hashes)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_icon_hashes", "message": "hashes must contain 1 to 200 sha256 icon hashes"})
		return
	}
	var assets []database.IconAsset
	if err := h.DB.Where("hash IN ?", hashes).Find(&assets).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "icon_delete_failed"})
		return
	}
	if len(assets) == 0 {
		c.JSON(http.StatusOK, gin.H{"deleted": 0})
		return
	}
	uid := c.GetUint("user_id")
	if !iconCanDeleteAny(h.DB, uid) {
		for _, asset := range assets {
			if asset.CreatedBy != uid {
				c.JSON(http.StatusForbidden, gin.H{"error": "icon_forbidden", "message": iconForeignMessage})
				return
			}
		}
	}
	err := h.DB.Transaction(func(tx *gorm.DB) error {
		for _, asset := range assets {
			if err := tx.Delete(&database.IconAsset{}, asset.ID).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "icon_delete_failed"})
		return
	}
	// Rows are gone first: a leftover file is an invisible orphan, while a row
	// without bytes would be a broken entry in the library.
	for _, asset := range assets {
		_ = os.Remove(h.iconPath(asset))
	}
	if !auditOK(c, h.DB, "icon.delete", strconv.Itoa(len(assets))+" icon") {
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": len(assets)})
}

func (h *IconHandler) iconPath(asset database.IconAsset) string {
	// Hash and Ext are validated on the way in (hex digest plus a fixed set of
	// extensions), so joining them cannot escape StorageDir.
	return filepath.Join(h.StorageDir, asset.Hash+"."+asset.Ext)
}

func (h *IconHandler) writeIconFile(asset database.IconAsset, data []byte) error {
	if err := os.MkdirAll(h.StorageDir, 0o750); err != nil {
		return err
	}
	return os.WriteFile(h.iconPath(asset), data, 0o600)
}

func iconAssetURL(hash, ext string) string { return iconURLPrefix + hash + "." + ext }

func iconCanDeleteAny(db *gorm.DB, uid uint) bool {
	if uid == 0 {
		return false
	}
	var count int64
	err := db.Table("user_roles").
		Joins("JOIN roles ON roles.id = user_roles.role_id").
		Joins("JOIN role_permissions ON role_permissions.role_id = roles.id").
		Joins("JOIN permissions ON permissions.id = role_permissions.permission_id").
		Where("user_roles.user_id = ? AND permissions.code IN ?", uid, []string{"settings.write", "system.admin"}).
		Count(&count).Error
	return err == nil && count > 0
}

func iconPagination(c *gin.Context) (int, int) {
	page := iconDefaultPage
	if value := strings.TrimSpace(c.Query("page")); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil && parsed > 0 {
			page = parsed
		}
	}
	if page > iconMaxPage {
		page = iconMaxPage
	}
	pageSize := iconDefaultPerPage
	if value := strings.TrimSpace(c.Query("page_size")); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil && parsed > 0 {
			pageSize = parsed
		}
	}
	if pageSize > iconMaxPerPage {
		pageSize = iconMaxPerPage
	}
	return page, pageSize
}

func normalizeIconHashes(raw []string) ([]string, bool) {
	if len(raw) == 0 || len(raw) > iconMaxDeleteCount {
		return nil, false
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, value := range raw {
		hash := strings.ToLower(strings.TrimSpace(value))
		if !iconHashPattern.MatchString(hash) {
			return nil, false
		}
		if _, ok := seen[hash]; ok {
			continue
		}
		seen[hash] = struct{}{}
		out = append(out, hash)
	}
	if len(out) == 0 {
		return nil, false
	}
	return out, true
}

// escapeIconLike neutralises LIKE wildcards in a user supplied search term. '!'
// is used as the escape character because it needs no dialect-specific quoting.
func escapeIconLike(value string) string {
	return strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(value)
}

func iconETagMatches(header, etag string) bool {
	for _, candidate := range strings.Split(header, ",") {
		candidate = strings.TrimSpace(candidate)
		if candidate == "*" || candidate == etag || strings.TrimPrefix(candidate, "W/") == etag {
			return true
		}
	}
	return false
}

// sanitizeIconName keeps the client file name for display only. It never takes
// part in path construction, so only length and control characters matter.
func sanitizeIconName(raw, fallback string) string {
	name := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	name = strings.TrimSpace(filepath.Base(name))
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." || name == "/" {
		return fallback
	}
	if utf8.RuneCountInString(name) > iconMaxNameRunes {
		name = string([]rune(name)[:iconMaxNameRunes])
	}
	return name
}

// detectIconKind identifies the image by its magic bytes. Client headers and
// extensions are never trusted for this decision.
func detectIconKind(data []byte) (string, string, bool) {
	switch {
	case len(data) >= 6 && data[0] == 0 && data[1] == 0 && data[2] == 1 && data[3] == 0 && (data[4] != 0 || data[5] != 0):
		return "ico", "image/x-icon", true
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		return "png", "image/png", true
	case bytes.HasPrefix(data, []byte("\xff\xd8\xff")):
		return "jpg", "image/jpeg", true
	case bytes.HasPrefix(data, []byte("GIF87a")), bytes.HasPrefix(data, []byte("GIF89a")):
		return "gif", "image/gif", true
	case len(data) >= 12 && bytes.HasPrefix(data, []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")):
		return "webp", "image/webp", true
	}
	return "", "", false
}

// looksLikeSVG runs before the raster check so an SVG is routed to the SVG
// validator rather than being reported as a generic unsupported type.
func looksLikeSVG(data []byte) bool {
	head := data
	if len(head) > 512 {
		head = head[:512]
	}
	head = bytes.TrimLeft(bytes.TrimPrefix(head, []byte{0xef, 0xbb, 0xbf}), " \t\r\n")
	lower := bytes.ToLower(head)
	for {
		switch {
		case bytes.HasPrefix(lower, []byte("<?xml")):
			end := bytes.Index(lower, []byte("?>"))
			if end < 0 {
				return false
			}
			lower = bytes.TrimLeft(lower[end+2:], " \t\r\n")
		case bytes.HasPrefix(lower, []byte("<!--")):
			end := bytes.Index(lower, []byte("-->"))
			if end < 0 {
				return false
			}
			lower = bytes.TrimLeft(lower[end+3:], " \t\r\n")
		default:
			return bytes.HasPrefix(lower, []byte("<svg")) || bytes.HasPrefix(lower, []byte("<!doctype svg"))
		}
	}
}

// svgBlockedElements are elements that can run script, load another document
// or pull in external resources. The upload is rendered as a passive image, but
// the stored URL is public and can also be navigated to directly.
var svgBlockedElements = map[string]bool{
	"script": true, "foreignobject": true, "iframe": true, "embed": true,
	"object": true, "audio": true, "video": true, "handler": true, "listener": true,
	"a": true, "image": true, "feimage": true,
	"animate": true, "animatecolor": true, "animatemotion": true, "animatetransform": true,
	"set": true, "discard": true,
}

// validateIconSVG walks the document and rejects anything active: non-SVG
// roots, blocked elements, event handler attributes, external href targets and
// CSS that reaches outside the file. It does not rewrite the bytes, so the
// stored SVG keeps its namespaces and styling exactly as uploaded.
func validateIconSVG(data []byte) error {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true
	rootSeen := false
	styleDepth := 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.Directive:
			return errors.New("svg directive not allowed")
		case xml.StartElement:
			name := strings.ToLower(t.Name.Local)
			if !rootSeen {
				rootSeen = true
				if name != "svg" {
					return errors.New("svg root element required")
				}
			}
			if svgBlockedElements[name] {
				return errors.New("svg element not allowed: " + name)
			}
			for _, attr := range t.Attr {
				if err := validateSVGAttr(attr); err != nil {
					return err
				}
			}
			if name == "style" {
				styleDepth++
			}
		case xml.EndElement:
			if strings.ToLower(t.Name.Local) == "style" && styleDepth > 0 {
				styleDepth--
			}
		case xml.CharData:
			if styleDepth > 0 && svgDangerousCSS(string(t)) {
				return errors.New("svg style not allowed")
			}
		}
	}
	if !rootSeen {
		return errors.New("empty svg")
	}
	return nil
}

func validateSVGAttr(attr xml.Attr) error {
	name := strings.ToLower(attr.Name.Local)
	if strings.HasPrefix(name, "on") {
		return errors.New("svg event handler not allowed")
	}
	value := strings.ToLower(strings.TrimSpace(attr.Value))
	if name == "href" && !strings.HasPrefix(value, "#") {
		return errors.New("svg external reference not allowed")
	}
	if strings.Contains(value, "javascript:") {
		return errors.New("svg script url not allowed")
	}
	if name == "style" && svgDangerousCSS(value) {
		return errors.New("svg style not allowed")
	}
	return nil
}

// svgDangerousCSS reports CSS that can execute code or fetch a remote resource.
// url() is allowed only when it points at a local fragment (#gradient, #clip).
func svgDangerousCSS(value string) bool {
	lower := strings.ToLower(value)
	if strings.Contains(lower, "javascript:") || strings.Contains(lower, "expression(") || strings.Contains(lower, "@import") {
		return true
	}
	for {
		idx := strings.Index(lower, "url(")
		if idx < 0 {
			return false
		}
		rest := strings.TrimLeft(lower[idx+4:], " \t\r\n'\"")
		if !strings.HasPrefix(rest, "#") {
			return true
		}
		lower = rest
	}
}
