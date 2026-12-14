package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"github.com/gin-gonic/gin"
)

// callCardRoute registers one concrete route shape so gin populates c.Param.
func callCardRoute(t *testing.T, uid uint, method, route, requestPath, body string, fn func(*gin.Context)) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Handle(method, route, func(c *gin.Context) { c.Set("user_id", uid); fn(c) })
	req := httptest.NewRequest(method, requestPath, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestCreateCardStoresEndpointsAndNote(t *testing.T) {
	db := testDashboardDB(t)
	h := &DashboardHandler{DB: db}
	group := database.DashboardGroup{DashboardID: 1, UserID: 21, Title: "Mine"}
	if err := db.Create(&group).Error; err != nil {
		t.Fatal(err)
	}
	body := `{"title":"NAS","url_lan":"http://192.168.1.10:5000","url_wan":"https://nas.example.com","note":"只在登录后显示"}` + `,"kind":"link"}`
	w := callCardRoute(t, 21, http.MethodPost, "/groups/:id/cards", "/groups/"+strconv.Itoa(int(group.ID))+"/cards", body, h.CreateCard)
	if w.Code != 201 {
		t.Fatalf("expected created, got %d: %s", w.Code, w.Body.String())
	}
	var card database.DashboardCard
	if err := db.Where("group_id = ?", group.ID).First(&card).Error; err != nil {
		t.Fatal(err)
	}
	if card.URLLan != "http://192.168.1.10:5000" || card.URLWan != "https://nas.example.com" || card.Note != "只在登录后显示" {
		t.Fatalf("endpoints/note not persisted: %+v", card)
	}
}

func TestCardRejectsInvalidEndpointAndRequiresOne(t *testing.T) {
	db := testDashboardDB(t)
	h := &DashboardHandler{DB: db}
	group := database.DashboardGroup{DashboardID: 1, UserID: 22, Title: "Mine"}
	if err := db.Create(&group).Error; err != nil {
		t.Fatal(err)
	}
	path := "/groups/" + strconv.Itoa(int(group.ID)) + "/cards"
	for name, body := range map[string]string{
		"unsafe lan":       `{"title":"x","url_lan":"javascript:alert(1)"}`,
		"unsafe wan":       `{"title":"x","url":"https://ok.example","url_wan":"file:///etc/passwd"}`,
		"link without url": `{"title":"x","kind":"link","note":"only a note"}`,
	} {
		w := callCardRoute(t, 22, http.MethodPost, "/groups/:id/cards", path, body, h.CreateCard)
		if w.Code != 400 {
			t.Fatalf("%s: expected 400, got %d: %s", name, w.Code, w.Body.String())
		}
	}
	// Note cards may exist without any address.
	w := callCardRoute(t, 22, http.MethodPost, "/groups/:id/cards", path, `{"title":"memo","kind":"note","note":"备忘"}`, h.CreateCard)
	if w.Code != 201 {
		t.Fatalf("note card should be accepted, got %d: %s", w.Code, w.Body.String())
	}
}

func TestMoveCardAcrossGroupsRenumbersBoth(t *testing.T) {
	db := testDashboardDB(t)
	h := &DashboardHandler{DB: db}
	a := database.DashboardGroup{DashboardID: 1, UserID: 23, Title: "A"}
	b := database.DashboardGroup{DashboardID: 1, UserID: 23, Title: "B"}
	for _, g := range []*database.DashboardGroup{&a, &b} {
		if err := db.Create(g).Error; err != nil {
			t.Fatal(err)
		}
	}
	first := database.DashboardCard{GroupID: a.ID, UserID: 23, Title: "first", URL: "https://one.example", Kind: "link", Size: "1x1", SortOrder: 0}
	second := database.DashboardCard{GroupID: a.ID, UserID: 23, Title: "second", URL: "https://two.example", Kind: "link", Size: "1x1", SortOrder: 1}
	moved := database.DashboardCard{GroupID: a.ID, UserID: 23, Title: "moved", URL: "https://three.example", Kind: "link", Size: "1x1", SortOrder: 2}
	existing := database.DashboardCard{GroupID: b.ID, UserID: 23, Title: "existing", URL: "https://four.example", Kind: "link", Size: "1x1", SortOrder: 0}
	for _, c := range []*database.DashboardCard{&first, &second, &moved, &existing} {
		if err := db.Create(c).Error; err != nil {
			t.Fatal(err)
		}
	}
	body := `{"group_id":` + strconv.Itoa(int(b.ID)) + `,"position":1}`
	w := callCardRoute(t, 23, http.MethodPatch, "/cards/:cardId/move", "/cards/"+strconv.Itoa(int(moved.ID))+"/move", body, h.MoveCard)
	if w.Code != 204 {
		t.Fatalf("expected 204, got %d: %s", w.Code, w.Body.String())
	}
	var source []database.DashboardCard
	db.Where("group_id = ?", a.ID).Order("sort_order asc").Find(&source)
	if len(source) != 2 || source[0].SortOrder != 0 || source[1].SortOrder != 1 {
		t.Fatalf("source group not renumbered: %+v", source)
	}
	var target []database.DashboardCard
	db.Where("group_id = ?", b.ID).Order("sort_order asc").Find(&target)
	if len(target) != 2 || target[0].ID != existing.ID || target[1].ID != moved.ID {
		t.Fatalf("target order wrong: %+v", target)
	}
	// A card owned by someone else cannot be moved into another user's group.
	w = callCardRoute(t, 24, http.MethodPatch, "/cards/:cardId/move", "/cards/"+strconv.Itoa(int(moved.ID))+"/move", body, h.MoveCard)
	if w.Code != 404 {
		t.Fatalf("cross-owner move must be 404, got %d", w.Code)
	}
	w = callCardRoute(t, 23, http.MethodPatch, "/cards/:cardId/move", "/cards/"+strconv.Itoa(int(moved.ID))+"/move", `{"group_id":9999,"position":0}`, h.MoveCard)
	if w.Code != 404 {
		t.Fatalf("unknown target group must be 404, got %d", w.Code)
	}
}

func TestPublicDashboardUsesPublicAddressAndHidesNote(t *testing.T) {
	db := platformTestDB(t)
	db.Model(&database.SystemSetting{}).Where("key=?", "public_access_enabled").Update("value", "true")
	group := database.DashboardGroup{DashboardID: 1, UserID: 1, Title: "Public"}
	if err := db.Create(&group).Error; err != nil {
		t.Fatal(err)
	}
	card := database.DashboardCard{
		GroupID: group.ID, UserID: 1, Title: "NAS", Kind: "link", Size: "1x1",
		URLLan: "http://192.168.1.10:5000", URLWan: "https://nas.example.com",
		Note: "内网专用备注", Description: "公开说明", IsPublic: true,
	}
	if err := db.Create(&card).Error; err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/public", (&PublicDashboardHandler{DB: db}).Get)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/public", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "192.168.1.10") || strings.Contains(body, "内网专用备注") {
		t.Fatalf("public response leaked private data: %s", body)
	}
	var payload struct {
		Data struct {
			Groups []struct {
				Cards []map[string]any `json:"cards"`
			} `json:"groups"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Data.Groups) != 1 || len(payload.Data.Groups[0].Cards) != 1 {
		t.Fatalf("unexpected payload: %+v", payload)
	}
	if got := payload.Data.Groups[0].Cards[0]["url"]; got != "https://nas.example.com" {
		t.Fatalf("public url should be the wan address, got %v", got)
	}
	if _, ok := payload.Data.Groups[0].Cards[0]["note"]; ok {
		t.Fatal("public response must not expose note")
	}
}
