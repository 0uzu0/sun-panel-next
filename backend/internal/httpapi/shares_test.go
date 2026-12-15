package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func shareTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	// migrateShares is unexported in internal/database; AutoMigrate the same
	// model here so this package can build its own schema.
	if err = db.AutoMigrate(&database.ShareLink{}, &database.DashboardGroup{}, &database.DashboardCard{}, &database.DashboardCardAddress{}); err != nil {
		t.Fatal(err)
	}
	return db
}

// shareTestEngine registers exactly the routes shares.go is meant to serve and
// injects the caller's user id, so the tests never depend on router.go.
func shareTestEngine(t *testing.T, db *gorm.DB, uid *uint) (*gin.Engine, *ShareHandler) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	handler := NewShareHandler(db)
	r := gin.New()
	authed := r.Group("/api/v1", func(c *gin.Context) {
		c.Set("user_id", *uid)
		c.Next()
	})
	authed.POST("/shares", handler.Create)
	authed.GET("/shares", handler.List)
	authed.DELETE("/shares/:shareId", handler.Delete)
	r.GET("/api/v1/share/:token", handler.Public)
	return r, handler
}

func shareDo(t *testing.T, r *gin.Engine, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func shareDecode(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatalf("response is not JSON (%d): %s", w.Code, w.Body.String())
	}
	return payload
}

func shareSeedGroup(t *testing.T, db *gorm.DB, uid uint) database.DashboardGroup {
	t.Helper()
	group := database.DashboardGroup{DashboardID: 1, UserID: uid, Title: "Team"}
	if err := db.Create(&group).Error; err != nil {
		t.Fatal(err)
	}
	return group
}

func shareCreateLink(t *testing.T, r *gin.Engine, body string) map[string]any {
	t.Helper()
	w := shareDo(t, r, http.MethodPost, "/api/v1/shares", body, nil)
	if w.Code != http.StatusCreated {
		t.Fatalf("create share: want 201, got %d: %s", w.Code, w.Body.String())
	}
	return shareDecode(t, w)
}

func TestShareGroupScopeReturnsEveryCard(t *testing.T) {
	db := shareTestDB(t)
	owner := uint(7)
	group := shareSeedGroup(t, db, owner)
	// One public and two private cards: a group link is an explicit grant for
	// the whole group, so all three must be listed.
	cards := []database.DashboardCard{
		{GroupID: group.ID, UserID: owner, Title: "Private wiki", URL: "https://wiki.example", Icon: "wiki", Size: "1x1", Kind: "link", SortOrder: 2, IsPublic: false},
		{GroupID: group.ID, UserID: owner, Title: "Public docs", URL: "https://docs.example", Icon: "docs", Size: "2x1", Kind: "link", SortOrder: 0, IsPublic: true},
		{GroupID: group.ID, UserID: owner, Title: "Notes", URL: "", Icon: "note", Size: "1x1", Kind: "note", SortOrder: 1},
	}
	for i := range cards {
		if err := db.Create(&cards[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	otherGroup := shareSeedGroup(t, db, 99)
	if err := db.Create(&database.DashboardCard{GroupID: otherGroup.ID, UserID: 99, Title: "Foreign", URL: "https://foreign.example"}).Error; err != nil {
		t.Fatal(err)
	}
	uid := owner
	r, _ := shareTestEngine(t, db, &uid)
	link := shareCreateLink(t, r, `{"scope":"group","target_id":`+itoa(group.ID)+`}`)
	if link["scope"] != "group" || link["has_password"] != false {
		t.Fatalf("unexpected link view: %+v", link)
	}
	if link["expires_at"] != nil {
		t.Fatalf("expires_at must be null for a link without expiry: %+v", link)
	}
	token, _ := link["token"].(string)
	if token == "" {
		t.Fatalf("token missing from create response: %+v", link)
	}
	w := shareDo(t, r, http.MethodGet, "/api/v1/share/"+token, "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("public fetch: want 200, got %d: %s", w.Code, w.Body.String())
	}
	payload := shareDecode(t, w)
	if payload["scope"] != "group" {
		t.Fatalf("want group scope: %+v", payload)
	}
	groupView, _ := payload["group"].(map[string]any)
	if groupView["title"] != "Team" {
		t.Fatalf("want group title Team: %+v", payload)
	}
	rawCards, _ := payload["cards"].([]any)
	if len(rawCards) != 3 {
		t.Fatalf("want all three group cards, got %d: %+v", len(rawCards), payload)
	}
	first, _ := rawCards[0].(map[string]any)
	if first["title"] != "Public docs" {
		t.Fatalf("cards must be ordered by sort_order: %+v", rawCards)
	}
	for _, raw := range rawCards {
		card, _ := raw.(map[string]any)
		if _, ok := card["description"]; ok {
			t.Fatalf("description must never be public: %+v", card)
		}
		if _, ok := card["note"]; ok {
			t.Fatalf("note must never be public: %+v", card)
		}
		if _, ok := card["url"]; !ok {
			t.Fatalf("card needs a url field: %+v", card)
		}
	}
}

func TestShareCardScopeReturnsSingleCard(t *testing.T) {
	db := shareTestDB(t)
	owner := uint(11)
	group := shareSeedGroup(t, db, owner)
	card := database.DashboardCard{GroupID: group.ID, UserID: owner, Title: "Only me", URL: "https://only.example", Icon: "star", Size: "2x2", Kind: "link"}
	if err := db.Create(&card).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&database.DashboardCard{GroupID: group.ID, UserID: owner, Title: "Sibling", URL: "https://sibling.example"}).Error; err != nil {
		t.Fatal(err)
	}
	uid := owner
	r, _ := shareTestEngine(t, db, &uid)
	link := shareCreateLink(t, r, `{"scope":"card","target_id":`+itoa(card.ID)+`}`)
	w := shareDo(t, r, http.MethodGet, "/api/v1/share/"+link["token"].(string), "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("public card fetch: want 200, got %d: %s", w.Code, w.Body.String())
	}
	payload := shareDecode(t, w)
	if payload["scope"] != "card" {
		t.Fatalf("want card scope: %+v", payload)
	}
	if _, ok := payload["cards"]; ok {
		t.Fatalf("card scope must not return a card list: %+v", payload)
	}
	view, _ := payload["card"].(map[string]any)
	if view["title"] != "Only me" || view["url"] != "https://only.example" || view["size"] != "2x2" || view["kind"] != "link" {
		t.Fatalf("unexpected card payload: %+v", view)
	}
}

func TestSharePasswordProtectionAndRateLimit(t *testing.T) {
	db := shareTestDB(t)
	owner := uint(21)
	group := shareSeedGroup(t, db, owner)
	if err := db.Create(&database.DashboardCard{GroupID: group.ID, UserID: owner, Title: "Secret", URL: "https://secret.example"}).Error; err != nil {
		t.Fatal(err)
	}
	uid := owner
	r, _ := shareTestEngine(t, db, &uid)
	link := shareCreateLink(t, r, `{"scope":"group","target_id":`+itoa(group.ID)+`,"password":"share-secret-1"}`)
	if link["has_password"] != true {
		t.Fatalf("password flag missing: %+v", link)
	}
	path := "/api/v1/share/" + link["token"].(string)
	if w := shareDo(t, r, http.MethodGet, path, "", nil); w.Code != http.StatusUnauthorized || !strings.Contains(w.Body.String(), "password required") {
		t.Fatalf("missing password: want 401 password required, got %d: %s", w.Code, w.Body.String())
	}
	if w := shareDo(t, r, http.MethodGet, path+"?password=wrong-one", "", nil); w.Code != http.StatusUnauthorized || !strings.Contains(w.Body.String(), "password incorrect") {
		t.Fatalf("wrong password: want 401 password incorrect, got %d: %s", w.Code, w.Body.String())
	}
	// Header form, and a success must clear the failure recorded above.
	if w := shareDo(t, r, http.MethodGet, path, "", map[string]string{"X-Share-Password": "share-secret-1"}); w.Code != http.StatusOK {
		t.Fatalf("correct header password: want 200, got %d: %s", w.Code, w.Body.String())
	}
	for attempt := 0; attempt < 5; attempt++ {
		w := shareDo(t, r, http.MethodGet, path+"?password=nope-"+itoa(uint(attempt)), "", nil)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("wrong password %d: want 401, got %d: %s", attempt, w.Code, w.Body.String())
		}
	}
	// Locked out: even the correct password is refused now.
	w := shareDo(t, r, http.MethodGet, path+"?password=share-secret-1", "", nil)
	if w.Code != http.StatusTooManyRequests || !strings.Contains(w.Body.String(), "too many password attempts") {
		t.Fatalf("after five failures: want 429 too many password attempts, got %d: %s", w.Code, w.Body.String())
	}
}

func TestShareExpiredLink(t *testing.T) {
	db := shareTestDB(t)
	owner := uint(31)
	group := shareSeedGroup(t, db, owner)
	uid := owner
	r, _ := shareTestEngine(t, db, &uid)
	link := shareCreateLink(t, r, `{"scope":"group","target_id":`+itoa(group.ID)+`,"expires_in_hours":1}`)
	if link["expires_at"] == nil {
		t.Fatalf("expires_at must be set: %+v", link)
	}
	// Move the expiry into the past instead of waiting an hour.
	if err := db.Model(&database.ShareLink{}).Where("id = ?", link["id"]).Update("expires_at", time.Now().UTC().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	w := shareDo(t, r, http.MethodGet, "/api/v1/share/"+link["token"].(string), "", nil)
	if w.Code != http.StatusGone || !strings.Contains(w.Body.String(), "share expired") {
		t.Fatalf("expired link: want 410 share expired, got %d: %s", w.Code, w.Body.String())
	}
}

func TestShareUnknownToken(t *testing.T) {
	db := shareTestDB(t)
	uid := uint(41)
	r, _ := shareTestEngine(t, db, &uid)
	w := shareDo(t, r, http.MethodGet, "/api/v1/share/does-not-exist", "", nil)
	if w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), "share not found") {
		t.Fatalf("unknown token: want 404 share not found, got %d: %s", w.Code, w.Body.String())
	}
}

func TestShareDeleteOwnership(t *testing.T) {
	db := shareTestDB(t)
	owner := uint(51)
	group := shareSeedGroup(t, db, owner)
	uid := owner
	r, _ := shareTestEngine(t, db, &uid)
	link := shareCreateLink(t, r, `{"scope":"group","target_id":`+itoa(group.ID)+`}`)
	sharePath := "/api/v1/shares/" + itoa(uint(link["id"].(float64)))
	uid = 52
	if w := shareDo(t, r, http.MethodDelete, sharePath, "", nil); w.Code != http.StatusForbidden {
		t.Fatalf("deleting somebody else's share: want 403, got %d: %s", w.Code, w.Body.String())
	}
	uid = owner
	if w := shareDo(t, r, http.MethodDelete, sharePath, "", nil); w.Code != http.StatusNoContent {
		t.Fatalf("deleting own share: want 204, got %d: %s", w.Code, w.Body.String())
	}
	if w := shareDo(t, r, http.MethodGet, "/api/v1/share/"+link["token"].(string), "", nil); w.Code != http.StatusNotFound {
		t.Fatalf("revoked share must stop resolving, got %d", w.Code)
	}
	if w := shareDo(t, r, http.MethodDelete, sharePath, "", nil); w.Code != http.StatusNotFound {
		t.Fatalf("deleting a missing share: want 404, got %d: %s", w.Code, w.Body.String())
	}
}

func TestShareListNeverLeaksPasswordHash(t *testing.T) {
	db := shareTestDB(t)
	owner := uint(61)
	group := shareSeedGroup(t, db, owner)
	uid := owner
	r, _ := shareTestEngine(t, db, &uid)
	link := shareCreateLink(t, r, `{"scope":"group","target_id":`+itoa(group.ID)+`,"password":"list-secret-9"}`)
	var stored database.ShareLink
	if err := db.Where("id = ?", link["id"]).First(&stored).Error; err != nil {
		t.Fatal(err)
	}
	if stored.PasswordHash == "" || !strings.HasPrefix(stored.PasswordHash, "$argon2id$") {
		t.Fatalf("password must be stored as an argon2id hash: %q", stored.PasswordHash)
	}
	w := shareDo(t, r, http.MethodGet, "/api/v1/shares", "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("list shares: want 200, got %d: %s", w.Code, w.Body.String())
	}
	body := w.Body.String()
	for _, leak := range []string{stored.PasswordHash, "argon2", "password_hash"} {
		if strings.Contains(body, leak) {
			t.Fatalf("list response leaks %q: %s", leak, body)
		}
	}
	payload := shareDecode(t, w)
	items, _ := payload["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("want one share in the list: %+v", payload)
	}
	item, _ := items[0].(map[string]any)
	if item["has_password"] != true || item["token"] != link["token"] {
		t.Fatalf("unexpected list item: %+v", item)
	}
}

func TestShareCreateValidationAndOwnership(t *testing.T) {
	db := shareTestDB(t)
	owner := uint(71)
	group := shareSeedGroup(t, db, owner)
	uid := owner
	r, _ := shareTestEngine(t, db, &uid)
	if w := shareDo(t, r, http.MethodPost, "/api/v1/shares", `{"scope":"dashboard","target_id":`+itoa(group.ID)+`}`, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("bad scope: want 400, got %d: %s", w.Code, w.Body.String())
	}
	if w := shareDo(t, r, http.MethodPost, "/api/v1/shares", `{"scope":"group","target_id":`+itoa(group.ID)+`,"password":"short"}`, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("short password: want 400, got %d: %s", w.Code, w.Body.String())
	}
	if w := shareDo(t, r, http.MethodPost, "/api/v1/shares", `{"scope":"group","target_id":`+itoa(group.ID)+`,"expires_in_hours":-1}`, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("negative expiry: want 400, got %d: %s", w.Code, w.Body.String())
	}
	uid = 72
	if w := shareDo(t, r, http.MethodPost, "/api/v1/shares", `{"scope":"group","target_id":`+itoa(group.ID)+`}`, nil); w.Code != http.StatusNotFound {
		t.Fatalf("sharing a foreign group: want 404, got %d: %s", w.Code, w.Body.String())
	}
	uid = owner
	if w := shareDo(t, r, http.MethodPost, "/api/v1/shares", `{"scope":"card","target_id":`+itoa(group.ID)+`}`, nil); w.Code != http.StatusNotFound {
		t.Fatalf("sharing a missing card: want 404, got %d: %s", w.Code, w.Body.String())
	}
}

func TestSharePublicCardSurvivesDeletedTarget(t *testing.T) {
	db := shareTestDB(t)
	owner := uint(81)
	group := shareSeedGroup(t, db, owner)
	card := database.DashboardCard{GroupID: group.ID, UserID: owner, Title: "Gone", URL: "https://gone.example"}
	if err := db.Create(&card).Error; err != nil {
		t.Fatal(err)
	}
	uid := owner
	r, _ := shareTestEngine(t, db, &uid)
	link := shareCreateLink(t, r, `{"scope":"card","target_id":`+itoa(card.ID)+`}`)
	if err := db.Delete(&database.DashboardCard{}, card.ID).Error; err != nil {
		t.Fatal(err)
	}
	w := shareDo(t, r, http.MethodGet, "/api/v1/share/"+link["token"].(string), "", nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("share pointing at a deleted card: want 404, got %d: %s", w.Code, w.Body.String())
	}
}

func itoa(value uint) string {
	if value == 0 {
		return "0"
	}
	var digits [20]byte
	index := len(digits)
	for value > 0 {
		index--
		digits[index] = byte('0' + value%10)
		value /= 10
	}
	return string(digits[index:])
}
