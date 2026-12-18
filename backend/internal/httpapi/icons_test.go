package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// iconTestEnv wires the icon routes into a bare engine. The production router is
// deliberately not used: the session and permission middleware are replaced by a
// header driven user id so the handler behaviour itself is what gets covered.
type iconTestEnv struct {
	db      *gorm.DB
	dir     string
	engine  *gin.Engine
	handler *IconHandler
}

func iconTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = database.MigrateIcons(db); err != nil {
		t.Fatal(err)
	}
	// Role tables back the settings.write escalation check; AuditEvent keeps the
	// delete audit trail from logging missing-table errors.
	if err = db.AutoMigrate(&database.Role{}, &database.Permission{}, &database.UserRole{}, &database.RolePermission{}, &database.AuditEvent{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func newIconTestEnv(t *testing.T) *iconTestEnv {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db := iconTestDB(t)
	dir := t.TempDir()
	handler := &IconHandler{DB: db, StorageDir: dir}
	engine := gin.New()
	engine.POST("/api/v1/uploads/icons", iconTestAuth(), handler.Upload)
	engine.GET("/api/v1/uploads/icons/:name", handler.Serve)
	engine.GET("/api/v1/icons", iconTestAuth(), handler.List)
	engine.DELETE("/api/v1/icons", iconTestAuth(), handler.Delete)
	return &iconTestEnv{db: db, dir: dir, engine: engine, handler: handler}
}

func iconTestAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		if uid, err := strconv.Atoi(c.GetHeader("X-Test-User")); err == nil && uid > 0 {
			c.Set("user_id", uint(uid))
		}
		c.Next()
	}
}

func (e *iconTestEnv) requestWith(t *testing.T, method, target string, headers map[string]string, body []byte, uid uint) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, bytes.NewReader(body))
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	if uid > 0 {
		req.Header.Set("X-Test-User", strconv.FormatUint(uint64(uid), 10))
	}
	w := httptest.NewRecorder()
	e.engine.ServeHTTP(w, req)
	return w
}

func (e *iconTestEnv) request(t *testing.T, method, target string, body []byte, uid uint) *httptest.ResponseRecorder {
	t.Helper()
	headers := map[string]string{}
	if body != nil {
		headers["Content-Type"] = "application/json"
	}
	return e.requestWith(t, method, target, headers, body, uid)
}

func (e *iconTestEnv) upload(t *testing.T, uid uint, filename string, data []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = part.Write(data); err != nil {
		t.Fatal(err)
	}
	if err = writer.Close(); err != nil {
		t.Fatal(err)
	}
	return e.requestWith(t, http.MethodPost, "/api/v1/uploads/icons",
		map[string]string{"Content-Type": writer.FormDataContentType()}, body.Bytes(), uid)
}

func decodeIconBody(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode response %q: %v", w.Body.String(), err)
	}
	return out
}

// iconPNGBytes builds a distinct fixture per tag. Only the magic prefix matters
// to the API, so the trailing bytes exist to give each upload its own hash.
func iconPNGBytes(tag byte) []byte {
	return append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{tag}, 32)...)
}

func iconHashOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func TestIconUploadPNGReturnsCanonicalURL(t *testing.T) {
	env := newIconTestEnv(t)
	data := iconPNGBytes('a')
	w := env.upload(t, 7, "My Logo.PNG", data)
	if w.Code != http.StatusCreated {
		t.Fatalf("upload = %d, want 201: %s", w.Code, w.Body.String())
	}
	body := decodeIconBody(t, w)
	hash := iconHashOf(data)
	if body["hash"] != hash {
		t.Fatalf("hash = %v, want %s", body["hash"], hash)
	}
	if want := "/api/v1/uploads/icons/" + hash + ".png"; body["url"] != want {
		t.Fatalf("url = %v, want %s", body["url"], want)
	}
	// The display name is kept as sent; it never takes part in path building.
	if body["name"] != "My Logo.PNG" {
		t.Fatalf("name = %v, want the original file name", body["name"])
	}
	if size, ok := body["size"].(float64); !ok || int(size) != len(data) {
		t.Fatalf("size = %v, want %d", body["size"], len(data))
	}
	if _, err := os.Stat(filepath.Join(env.dir, hash+".png")); err != nil {
		t.Fatalf("icon file must exist under the storage dir: %v", err)
	}
	var asset database.IconAsset
	if err := env.db.Where("hash = ?", hash).First(&asset).Error; err != nil {
		t.Fatal(err)
	}
	if asset.CreatedBy != 7 || asset.MimeType != "image/png" || asset.Size != int64(len(data)) {
		t.Fatalf("unexpected asset row: %+v", asset)
	}
}

func TestIconServeIsPublicCachedAndNotSniffable(t *testing.T) {
	env := newIconTestEnv(t)
	data := iconPNGBytes('b')
	uploaded := env.upload(t, 3, "icon.png", data)
	if uploaded.Code != http.StatusCreated {
		t.Fatalf("upload = %d, want 201: %s", uploaded.Code, uploaded.Body.String())
	}
	url := decodeIconBody(t, uploaded)["url"].(string)

	// No user header at all: anonymous visitors of the public dashboard must be
	// able to load the icon.
	served := env.request(t, http.MethodGet, url, nil, 0)
	if served.Code != http.StatusOK {
		t.Fatalf("serve = %d, want 200: %s", served.Code, served.Body.String())
	}
	if !bytes.Equal(served.Body.Bytes(), data) {
		t.Fatalf("served bytes differ from the upload")
	}
	if got := served.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q, want nosniff", got)
	}
	if got := served.Header().Get("Content-Type"); got != "image/png" {
		t.Fatalf("Content-Type = %q, want image/png", got)
	}
	if got := served.Header().Get("Content-Disposition"); got != "inline" {
		t.Fatalf("Content-Disposition = %q, want inline", got)
	}
	if got := served.Header().Get("Cache-Control"); !strings.Contains(got, "immutable") {
		t.Fatalf("Cache-Control = %q, want an immutable cache policy", got)
	}
	etag := served.Header().Get("ETag")
	if etag == "" {
		t.Fatal("icon response must carry an ETag")
	}
	notModified := env.requestWith(t, http.MethodGet, url, map[string]string{"If-None-Match": etag}, nil, 0)
	if notModified.Code != http.StatusNotModified {
		t.Fatalf("conditional GET = %d, want 304", notModified.Code)
	}
	if notModified.Body.Len() != 0 {
		t.Fatalf("304 response must not carry a body, got %q", notModified.Body.String())
	}
}

func TestIconUploadRejectsOversizedFile(t *testing.T) {
	env := newIconTestEnv(t)
	data := append(iconPNGBytes('c'), bytes.Repeat([]byte{0}, int(iconMaxBytes))...)
	w := env.upload(t, 1, "huge.png", data)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("oversized upload = %d, want 400: %s", w.Code, w.Body.String())
	}
	if got := decodeIconBody(t, w)["message"]; got != iconTooLargeMessage {
		t.Fatalf("message = %v, want %q", got, iconTooLargeMessage)
	}
	var count int64
	if err := env.db.Model(&database.IconAsset{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("rejected upload must not create a row, have %d", count)
	}
}

func TestIconUploadAcceptsValidSVG(t *testing.T) {
	env := newIconTestEnv(t)
	data := []byte(`<?xml version="1.0" encoding="UTF-8"?><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M4 4h16v16H4z"/></svg>`)
	w := env.upload(t, 1, "icon.svg", data)
	if w.Code != http.StatusCreated {
		t.Fatalf("svg upload = %d, want 201: %s", w.Code, w.Body.String())
	}
	url, _ := decodeIconBody(t, w)["url"].(string)
	if !strings.HasSuffix(url, ".svg") {
		t.Fatalf("svg url = %v, want a .svg suffix", url)
	}
	served := env.request(t, http.MethodGet, url, nil, 0)
	if served.Code != http.StatusOK {
		t.Fatalf("serve svg = %d, want 200", served.Code)
	}
	if got := served.Header().Get("Content-Type"); got != "image/svg+xml" {
		t.Fatalf("Content-Type = %q, want image/svg+xml", got)
	}
	if got := served.Header().Get("Content-Security-Policy"); !strings.Contains(got, "default-src 'none'") {
		t.Fatalf("Content-Security-Policy = %q, want default-src 'none'", got)
	}
	if got := served.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q, want nosniff", got)
	}
}

func TestIconUploadRejectsActiveSVG(t *testing.T) {
	env := newIconTestEnv(t)
	cases := map[string]string{
		"script element":  `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`,
		"event attribute": `<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"><rect width="8" height="8"/></svg>`,
		"external href":   `<svg xmlns="http://www.w3.org/2000/svg"><use href="https://example.com/x.svg#a"/></svg>`,
		"foreign object":  `<svg xmlns="http://www.w3.org/2000/svg"><foreignObject><div>x</div></foreignObject></svg>`,
		"doctype":         `<!DOCTYPE svg [<!ENTITY x "y">]><svg xmlns="http://www.w3.org/2000/svg"/>`,
		"style import":    `<svg xmlns="http://www.w3.org/2000/svg"><style>@import url(https://example.com/a.css);</style></svg>`,
		"style url":       `<svg xmlns="http://www.w3.org/2000/svg"><rect style="fill:url(https://example.com/a)"/></svg>`,
		"malformed":       `<svg xmlns="http://www.w3.org/2000/svg"><rect></svg>`,
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			w := env.upload(t, 1, "icon.svg", []byte(data))
			if w.Code != http.StatusBadRequest {
				t.Fatalf("svg upload = %d, want 400: %s", w.Code, w.Body.String())
			}
			if got := decodeIconBody(t, w)["error"]; got != "svg_invalid" {
				t.Fatalf("error = %v, want svg_invalid", got)
			}
		})
	}
	var count int64
	if err := env.db.Model(&database.IconAsset{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("rejected upload must not create a row, have %d", count)
	}
}

func TestIconUploadRejectsNonImageBytes(t *testing.T) {
	env := newIconTestEnv(t)
	// The file name claims png, but only the bytes are trusted.
	w := env.upload(t, 1, "totally-a.png", []byte("this is definitely not an image"))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("non-image upload = %d, want 400: %s", w.Code, w.Body.String())
	}
	if got := decodeIconBody(t, w)["error"]; got != "unsupported_icon_type" {
		t.Fatalf("error = %v, want unsupported_icon_type", got)
	}
}

func TestIconUploadDeduplicatesByHash(t *testing.T) {
	env := newIconTestEnv(t)
	data := iconPNGBytes('d')
	first := env.upload(t, 1, "first.png", data)
	if first.Code != http.StatusCreated {
		t.Fatalf("first upload = %d, want 201: %s", first.Code, first.Body.String())
	}
	second := env.upload(t, 2, "second.png", data)
	if second.Code != http.StatusOK {
		t.Fatalf("duplicate upload = %d, want 200: %s", second.Code, second.Body.String())
	}
	firstBody, secondBody := decodeIconBody(t, first), decodeIconBody(t, second)
	if firstBody["url"] != secondBody["url"] {
		t.Fatalf("duplicate upload url = %v, want %v", secondBody["url"], firstBody["url"])
	}
	var count int64
	if err := env.db.Model(&database.IconAsset{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("identical bytes must be stored once, have %d rows", count)
	}
	// Nothing is rewritten on a duplicate, so the first uploader's name stands.
	if secondBody["name"] != "first.png" {
		t.Fatalf("name = %v, want the stored name first.png", secondBody["name"])
	}
	matches, err := filepath.Glob(filepath.Join(env.dir, "*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("duplicate upload must keep one file, have %v", matches)
	}
}

func TestIconServeRejectsTraversalAndUnknownNames(t *testing.T) {
	env := newIconTestEnv(t)
	hash := strings.Repeat("a", 64)
	targets := []string{
		"/api/v1/uploads/icons/../../../../etc/passwd",
		"/api/v1/uploads/icons/..%2f..%2fetc%2fpasswd",
		"/api/v1/uploads/icons/" + hash + ".png/../../" + hash + ".png",
		"/api/v1/uploads/icons/" + hash + ".svg",
		"/api/v1/uploads/icons/" + strings.ToUpper(hash) + ".png",
		"/api/v1/uploads/icons/" + hash + ".png",
		"/api/v1/uploads/icons/not-a-hash.png",
	}
	for _, target := range targets {
		w := env.request(t, http.MethodGet, target, nil, 0)
		if w.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", target, w.Code)
		}
	}
}

func TestIconListPaginationAndNameFilter(t *testing.T) {
	env := newIconTestEnv(t)
	names := []string{"alpha-one.png", "beta-two.png", "alpha-three.png", "gamma-four.png", "alpha-five.png"}
	for i, name := range names {
		if w := env.upload(t, 1, name, iconPNGBytes(byte('A'+i))); w.Code != http.StatusCreated {
			t.Fatalf("upload %s = %d, want 201: %s", name, w.Code, w.Body.String())
		}
	}

	page1 := decodeIconBody(t, env.request(t, http.MethodGet, "/api/v1/icons?page=1&page_size=2", nil, 1))
	if page1["total"].(float64) != 5 || page1["page"].(float64) != 1 || page1["page_size"].(float64) != 2 {
		t.Fatalf("unexpected page envelope: %v", page1)
	}
	items := page1["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("page 1 returned %d items, want 2", len(items))
	}
	newest := items[0].(map[string]any)
	if newest["name"] != "alpha-five.png" {
		t.Fatalf("newest item = %v, want alpha-five.png (created_at DESC)", newest["name"])
	}
	if want := "/api/v1/uploads/icons/" + newest["hash"].(string) + ".png"; newest["url"] != want {
		t.Fatalf("item url = %v, want %s", newest["url"], want)
	}
	if newest["mime_type"] != "image/png" {
		t.Fatalf("mime_type = %v, want image/png", newest["mime_type"])
	}
	if _, ok := newest["created_at"]; !ok {
		t.Fatal("list item must expose created_at")
	}

	page2 := decodeIconBody(t, env.request(t, http.MethodGet, "/api/v1/icons?page=2&page_size=2", nil, 1))
	if got := page2["items"].([]any)[0].(map[string]any)["name"]; got != "alpha-three.png" {
		t.Fatalf("page 2 first item = %v, want alpha-three.png", got)
	}

	// The q filter is a case-insensitive name substring.
	filtered := decodeIconBody(t, env.request(t, http.MethodGet, "/api/v1/icons?q=ALPHA", nil, 1))
	if filtered["total"].(float64) != 3 || len(filtered["items"].([]any)) != 3 {
		t.Fatalf("q filter total = %v, want 3", filtered["total"])
	}

	// page_size is capped at 200 and a wildcard in q is matched literally.
	capped := decodeIconBody(t, env.request(t, http.MethodGet, "/api/v1/icons?page_size=5000", nil, 1))
	if capped["page_size"].(float64) != 200 {
		t.Fatalf("page_size = %v, want the 200 cap", capped["page_size"])
	}
	literal := decodeIconBody(t, env.request(t, http.MethodGet, "/api/v1/icons?q=%25", nil, 1))
	if literal["total"].(float64) != 0 {
		t.Fatalf("q=%% should match nothing, got %v matches", literal["total"])
	}
}

func TestIconDeleteOwnershipAndAtomicity(t *testing.T) {
	env := newIconTestEnv(t)
	own := decodeIconBody(t, env.upload(t, 1, "mine.png", iconPNGBytes('e')))
	other := decodeIconBody(t, env.upload(t, 2, "theirs.png", iconPNGBytes('f')))
	ownHash, otherHash := own["hash"].(string), other["hash"].(string)
	ownPath := filepath.Join(env.dir, ownHash+".png")

	// A batch that contains one foreign hash must reject the whole request.
	batch := fmt.Sprintf(`{"hashes":[%q,%q]}`, otherHash, ownHash)
	w := env.request(t, http.MethodDelete, "/api/v1/icons", []byte(batch), 2)
	if w.Code != http.StatusForbidden {
		t.Fatalf("foreign delete = %d, want 403: %s", w.Code, w.Body.String())
	}
	if got := decodeIconBody(t, w)["message"]; got != iconForeignMessage {
		t.Fatalf("message = %v, want %q", got, iconForeignMessage)
	}
	var count int64
	if err := env.db.Model(&database.IconAsset{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("a rejected delete must keep every row, have %d", count)
	}
	if _, err := os.Stat(ownPath); err != nil {
		t.Fatalf("a rejected delete must keep every file: %v", err)
	}

	// The owner may delete their own icon, row and file together.
	w = env.request(t, http.MethodDelete, "/api/v1/icons", []byte(fmt.Sprintf(`{"hashes":[%q]}`, ownHash)), 1)
	if w.Code != http.StatusOK {
		t.Fatalf("own delete = %d, want 200: %s", w.Code, w.Body.String())
	}
	if got := decodeIconBody(t, w)["deleted"].(float64); got != 1 {
		t.Fatalf("deleted = %v, want 1", got)
	}
	if err := env.db.Model(&database.IconAsset{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("after own delete rows = %d, want 1", count)
	}
	if _, err := os.Stat(ownPath); !os.IsNotExist(err) {
		t.Fatalf("icon file must be removed with its row, stat err = %v", err)
	}
	if w = env.request(t, http.MethodGet, "/api/v1/uploads/icons/"+ownHash+".png", nil, 0); w.Code != http.StatusNotFound {
		t.Fatalf("deleted icon serve = %d, want 404", w.Code)
	}

	// Unknown hashes are ignored rather than reported as an error.
	missing := strings.Repeat("0", 64)
	w = env.request(t, http.MethodDelete, "/api/v1/icons", []byte(fmt.Sprintf(`{"hashes":[%q]}`, missing)), 2)
	if w.Code != http.StatusOK {
		t.Fatalf("missing hash delete = %d, want 200: %s", w.Code, w.Body.String())
	}
	if got := decodeIconBody(t, w)["deleted"].(float64); got != 0 {
		t.Fatalf("deleted = %v, want 0 for a missing hash", got)
	}
}

func TestIconDeleteWithSettingsWritePermissionDeletesAnyIcon(t *testing.T) {
	env := newIconTestEnv(t)
	uploaded := decodeIconBody(t, env.upload(t, 1, "owned.png", iconPNGBytes('g')))
	hash := uploaded["hash"].(string)

	role := database.Role{Code: "curator", Name: "Curator"}
	if err := env.db.Create(&role).Error; err != nil {
		t.Fatal(err)
	}
	permission := database.Permission{Code: "settings.write", Description: "Manage system settings"}
	if err := env.db.Create(&permission).Error; err != nil {
		t.Fatal(err)
	}
	if err := env.db.Create(&database.UserRole{UserID: 9, RoleID: role.ID}).Error; err != nil {
		t.Fatal(err)
	}
	if err := env.db.Create(&database.RolePermission{RoleID: role.ID, PermissionID: permission.ID}).Error; err != nil {
		t.Fatal(err)
	}

	w := env.request(t, http.MethodDelete, "/api/v1/icons", []byte(fmt.Sprintf(`{"hashes":[%q]}`, hash)), 9)
	if w.Code != http.StatusOK {
		t.Fatalf("privileged delete = %d, want 200: %s", w.Code, w.Body.String())
	}
	if got := decodeIconBody(t, w)["deleted"].(float64); got != 1 {
		t.Fatalf("deleted = %v, want 1", got)
	}
}

func TestIconDeleteRejectsInvalidPayloads(t *testing.T) {
	env := newIconTestEnv(t)
	tooMany := make([]string, 0, iconMaxDeleteCount+1)
	for i := 0; i <= iconMaxDeleteCount; i++ {
		tooMany = append(tooMany, strconv.Quote(fmt.Sprintf("%064d", i)))
	}
	cases := map[string]string{
		"empty list":  `{"hashes":[]}`,
		"missing key": `{}`,
		"bad hash":    `{"hashes":["../etc/passwd"]}`,
		"too many":    `{"hashes":[` + strings.Join(tooMany, ",") + `]}`,
		"not json":    `hashes=1`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			w := env.request(t, http.MethodDelete, "/api/v1/icons", []byte(body), 1)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("delete with %s = %d, want 400: %s", name, w.Code, w.Body.String())
			}
		})
	}
}
