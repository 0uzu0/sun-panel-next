package httpapi

import (
	"bytes"
	"encoding/json"
	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func testDashboardDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&database.Dashboard{}, &database.DashboardGroup{}, &database.DashboardCard{}, &database.DashboardCardAddress{}, &database.NetworkRule{}); err != nil {
		t.Fatal(err)
	}
	return db
}
func callDashboard(t *testing.T, db *gorm.DB, uid uint, method, path, body string, fn func(*gin.Context)) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	// Gin only populates c.Param when the registered route contains a wildcard.
	// Keep the concrete URL for the request, but register the matching route shape.
	routePath := path
	switch {
	case strings.Contains(path, "/cards/order"):
		routePath = "/groups/:id/cards/order"
	case method == http.MethodPost && strings.Contains(path, "/cards"):
		routePath = "/groups/:id/cards"
	case method == http.MethodDelete && strings.HasPrefix(path, "/cards/"):
		routePath = "/cards/:cardId"
	case method == http.MethodPatch && strings.HasPrefix(path, "/cards/"):
		routePath = "/cards/:cardId"
	case method == http.MethodPatch && strings.HasPrefix(path, "/groups/"):
		routePath = "/groups/:id"
	case method == http.MethodPatch && strings.HasPrefix(path, "/monitor-layout"):
		routePath = "/monitor-layout"
	}
	r.Handle(method, routePath, func(c *gin.Context) { c.Set("user_id", uid); fn(c) })
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}
func TestDashboardGetCreatesOwnedDefault(t *testing.T) {
	db := testDashboardDB(t)
	h := &DashboardHandler{DB: db}
	w := callDashboard(t, db, 41, http.MethodGet, "/dashboard", "", h.Get)
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var groups int64
	db.Model(&database.DashboardGroup{}).Where("user_id = ?", 41).Count(&groups)
	if groups != 1 {
		t.Fatalf("expected one default group, got %d", groups)
	}
	var other int64
	db.Model(&database.Dashboard{}).Where("user_id = ?", 42).Count(&other)
	if other != 0 {
		t.Fatalf("unexpected dashboard for another user")
	}
}
func TestMonitorLayoutUpdatePersistsAndValidates(t *testing.T) {
	db := testDashboardDB(t)
	h := &DashboardHandler{DB: db}
	if w := callDashboard(t, db, 21, http.MethodGet, "/dashboard", "", h.Get); w.Code != http.StatusOK {
		t.Fatalf("expected dashboard to be created, got %d: %s", w.Code, w.Body.String())
	}
	valid := `{"widgets":[{"id":"disk","size":"2x1"},{"id":"cpu","size":"2x2"},{"id":"memory","size":"full"}]}`
	w := callDashboard(t, db, 21, http.MethodPatch, "/monitor-layout", valid, h.UpdateMonitorLayout)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	for _, body := range []string{
		`{"widgets":[{"id":"cpu","size":"1x1"}]}`,
		`{"widgets":[{"id":"cpu","size":"1x1"},{"id":"cpu","size":"1x1"},{"id":"disk","size":"1x1"}]}`,
		`{"widgets":[{"id":"cpu","size":"1x1"},{"id":"memory","size":"9x9"},{"id":"disk","size":"1x1"}]}`,
		`{"widgets":[{"id":"cpu","size":"1x1"},{"id":"memory","size":"2x4"},{"id":"disk","size":"1x1"}]}`,
	} {
		if w = callDashboard(t, db, 21, http.MethodPatch, "/monitor-layout", body, h.UpdateMonitorLayout); w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for %s, got %d: %s", body, w.Code, w.Body.String())
		}
	}
	w = callDashboard(t, db, 21, http.MethodGet, "/dashboard", "", h.Get)
	var got struct {
		Data struct {
			Widgets []database.MonitorWidget `json:"monitor_widgets"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Data.Widgets) != 3 || got.Data.Widgets[0] != (database.MonitorWidget{ID: "disk", Size: "2x1"}) ||
		got.Data.Widgets[1] != (database.MonitorWidget{ID: "cpu", Size: "2x2"}) ||
		got.Data.Widgets[2] != (database.MonitorWidget{ID: "memory", Size: "full"}) {
		t.Fatalf("unexpected persisted monitor layout: %+v", got.Data.Widgets)
	}
}
func TestDashboardCardOwnershipAndURLValidation(t *testing.T) {
	db := testDashboardDB(t)
	h := &DashboardHandler{DB: db}
	group := database.DashboardGroup{DashboardID: 1, UserID: 7, Title: "Mine"}
	if err := db.Create(&group).Error; err != nil {
		t.Fatal(err)
	}
	card := database.DashboardCard{GroupID: group.ID, UserID: 8, Title: "Other", URL: "https://example.com"}
	if err := db.Create(&card).Error; err != nil {
		t.Fatal(err)
	}
	w := callDashboard(t, db, 7, http.MethodDelete, "/cards/"+strconv.Itoa(int(card.ID)), "", h.DeleteCard)
	if w.Code != 404 {
		t.Fatalf("cross-owner delete should be 404, got %d", w.Code)
	}
	w = callDashboard(t, db, 7, http.MethodPost, "/groups/"+strconv.Itoa(int(group.ID))+"/cards", `{"title":"bad","url":"javascript:alert(1)"}`, h.CreateCard)
	if w.Code != 400 {
		t.Fatalf("unsafe URL should be rejected, got %d", w.Code)
	}
	var count int64
	db.Model(&database.DashboardCard{}).Where("id = ?", card.ID).Count(&count)
	if count != 1 {
		t.Fatal("cross-owner card was modified")
	}
}
func TestReorderCardsRequiresExactOwnedSet(t *testing.T) {
	db := testDashboardDB(t)
	h := &DashboardHandler{DB: db}
	group := database.DashboardGroup{DashboardID: 1, UserID: 9, Title: "Mine"}
	if err := db.Create(&group).Error; err != nil {
		t.Fatal(err)
	}
	a := database.DashboardCard{GroupID: group.ID, UserID: 9, Title: "A"}
	b := database.DashboardCard{GroupID: group.ID, UserID: 9, Title: "B"}
	if err := db.Create(&a).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&b).Error; err != nil {
		t.Fatal(err)
	}
	path := "/groups/" + strconv.Itoa(int(group.ID)) + "/cards/order"
	body := `{"ordered_ids":[` + strconv.Itoa(int(b.ID)) + "," + strconv.Itoa(int(a.ID)) + `]}`
	w := callDashboard(t, db, 9, http.MethodPatch, path, body, h.ReorderCards)
	if w.Code != 204 {
		t.Fatalf("expected reorder success, got %d: %s", w.Code, w.Body.String())
	}
	var got []database.DashboardCard
	db.Where("group_id = ?", group.ID).Order("sort_order asc").Find(&got)
	if len(got) != 2 || got[0].ID != b.ID || got[1].ID != a.ID {
		t.Fatalf("order not persisted: %+v", got)
	}
	w = callDashboard(t, db, 9, http.MethodPatch, path, `{"ordered_ids":[`+strconv.Itoa(int(a.ID))+`]}`, h.ReorderCards)
	if w.Code != 400 {
		t.Fatalf("partial reorder should fail, got %d", w.Code)
	}
}

// MySQL reports RowsAffected 0 for an UPDATE that sets a column to the value it
// already holds, so a "not found" decision based on RowsAffected made every
// no-op save look like a 404. These tests pin the behaviour that a save of
// unchanged values still succeeds.
func TestUpdateGroupWithUnchangedValuesSucceeds(t *testing.T) {
	db := testDashboardDB(t)
	h := &DashboardHandler{DB: db}
	group := database.DashboardGroup{DashboardID: 1, UserID: 11, Title: "Same"}
	if err := db.Create(&group).Error; err != nil {
		t.Fatal(err)
	}
	w := callDashboard(t, db, 11, http.MethodPatch, "/groups/"+strconv.Itoa(int(group.ID)), `{"title":"Same"}`, h.UpdateGroup)
	if w.Code != 204 {
		t.Fatalf("saving unchanged group values must succeed, got %d: %s", w.Code, w.Body.String())
	}
	w = callDashboard(t, db, 12, http.MethodPatch, "/groups/"+strconv.Itoa(int(group.ID)), `{"title":"Hijacked"}`, h.UpdateGroup)
	if w.Code != 404 {
		t.Fatalf("cross-owner group update must be 404, got %d", w.Code)
	}
	w = callDashboard(t, db, 11, http.MethodPatch, "/groups/9999", `{"title":"Missing"}`, h.UpdateGroup)
	if w.Code != 404 {
		t.Fatalf("missing group must be 404, got %d", w.Code)
	}
}

func TestUpdateCardWithUnchangedValuesSucceeds(t *testing.T) {
	db := testDashboardDB(t)
	h := &DashboardHandler{DB: db}
	card := database.DashboardCard{GroupID: 1, UserID: 13, Title: "Same", URL: "https://example.com", Kind: "link", Size: "1x1"}
	if err := db.Create(&card).Error; err != nil {
		t.Fatal(err)
	}
	body := `{"title":"Same","url":"https://example.com","kind":"link","size":"1x1"}`
	w := callDashboard(t, db, 13, http.MethodPatch, "/cards/"+strconv.Itoa(int(card.ID)), body, h.UpdateCard)
	if w.Code != 204 {
		t.Fatalf("saving unchanged card values must succeed, got %d: %s", w.Code, w.Body.String())
	}
	w = callDashboard(t, db, 14, http.MethodPatch, "/cards/"+strconv.Itoa(int(card.ID)), body, h.UpdateCard)
	if w.Code != 404 {
		t.Fatalf("cross-owner card update must be 404, got %d", w.Code)
	}
}
