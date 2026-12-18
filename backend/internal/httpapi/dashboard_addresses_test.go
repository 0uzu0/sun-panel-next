package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/0uzu0/sun-panel-next/backend/internal/config"
	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"github.com/0uzu0/sun-panel-next/backend/internal/security"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestCreateCardStoresMultipleAddressesAndMirrorsLegacyColumns(t *testing.T) {
	db := testDashboardDB(t)
	h := &DashboardHandler{DB: db}
	group := database.DashboardGroup{DashboardID: 1, UserID: 31, Title: "Mine"}
	if err := db.Create(&group).Error; err != nil {
		t.Fatal(err)
	}
	body := `{"title":"NAS","kind":"link","addresses":[
		{"label":"机房","scope":"office","url":"http://10.0.0.5:5000"},
		{"label":"家里","scope":"lan","url":"http://192.168.1.10:5000"},
		{"label":"外网","scope":"wan","url":"https://nas.example.com"}]}`
	w := callCardRoute(t, 31, http.MethodPost, "/groups/:id/cards", "/groups/"+strconv.Itoa(int(group.ID))+"/cards", body, h.CreateCard)
	if w.Code != 201 {
		t.Fatalf("expected created, got %d: %s", w.Code, w.Body.String())
	}
	var card database.DashboardCard
	if err := db.Where("group_id = ?", group.ID).First(&card).Error; err != nil {
		t.Fatal(err)
	}
	if card.URL != "http://10.0.0.5:5000" || card.URLLan != "http://192.168.1.10:5000" || card.URLWan != "https://nas.example.com" {
		t.Fatalf("legacy mirrors not synced: %+v", card)
	}
	var addresses []database.DashboardCardAddress
	if err := db.Where("card_id = ?", card.ID).Order("sort_order asc").Find(&addresses).Error; err != nil {
		t.Fatal(err)
	}
	if len(addresses) != 3 || addresses[0].Scope != "office" || addresses[0].Label != "机房" || addresses[1].Scope != "lan" || addresses[2].Scope != "wan" {
		t.Fatalf("unexpected addresses: %+v", addresses)
	}
}

func TestCardAddressValidationAndUpdateReplacesRows(t *testing.T) {
	db := testDashboardDB(t)
	h := &DashboardHandler{DB: db}
	group := database.DashboardGroup{DashboardID: 1, UserID: 32, Title: "Mine"}
	if err := db.Create(&group).Error; err != nil {
		t.Fatal(err)
	}
	path := "/groups/" + strconv.Itoa(int(group.ID)) + "/cards"
	for name, body := range map[string]string{
		"empty address list":   `{"title":"x","kind":"link","addresses":[]}`,
		"blank address url":    `{"title":"x","kind":"link","addresses":[{"scope":"lan","url":""}]}`,
		"unsafe scope":         `{"title":"x","kind":"link","addresses":[{"scope":"../etc","url":"https://ok.example"}]}`,
		"unsafe address":       `{"title":"x","kind":"link","addresses":[{"scope":"lan","url":"javascript:alert(1)"}]}`,
		"mixed unsafe address": `{"title":"x","kind":"link","addresses":[{"scope":"lan","url":"https://ok.example"},{"scope":"wan","url":"file:///etc/passwd"}]}`,
	} {
		w := callCardRoute(t, 32, http.MethodPost, "/groups/:id/cards", path, body, h.CreateCard)
		if w.Code != 400 {
			t.Fatalf("%s: expected 400, got %d: %s", name, w.Code, w.Body.String())
		}
	}
	w := callCardRoute(t, 32, http.MethodPost, "/groups/:id/cards", path, `{"title":"NAS","kind":"link","addresses":[{"label":"默认","scope":"default","url":"https://one.example"}]}`, h.CreateCard)
	if w.Code != 201 {
		t.Fatalf("expected created, got %d: %s", w.Code, w.Body.String())
	}
	var card database.DashboardCard
	db.Where("group_id = ?", group.ID).First(&card)
	updateBody := `{"title":"NAS","kind":"link","addresses":[{"label":"A","scope":"lan","url":"http://10.1.1.1"}]}`
	w = callCardRoute(t, 32, http.MethodPatch, "/cards/:cardId", "/cards/"+strconv.Itoa(int(card.ID)), updateBody, h.UpdateCard)
	if w.Code != 204 {
		t.Fatalf("expected 204, got %d: %s", w.Code, w.Body.String())
	}
	var addresses []database.DashboardCardAddress
	db.Where("card_id = ?", card.ID).Find(&addresses)
	if len(addresses) != 1 || addresses[0].URL != "http://10.1.1.1" || addresses[0].Scope != "lan" {
		t.Fatalf("addresses not replaced: %+v", addresses)
	}
	if err := db.First(&card, card.ID).Error; err != nil {
		t.Fatal(err)
	}
	if card.URL != "http://10.1.1.1" || card.URLLan != "http://10.1.1.1" || card.URLWan != "" {
		t.Fatalf("legacy mirrors not updated: %+v", card)
	}
	// A link card without any address must still be rejected.
	w = callCardRoute(t, 32, http.MethodPatch, "/cards/:cardId", "/cards/"+strconv.Itoa(int(card.ID)), `{"title":"NAS","kind":"link","addresses":[]}`, h.UpdateCard)
	if w.Code != 400 {
		t.Fatalf("expected 400 for link without address, got %d", w.Code)
	}
}

func TestDeleteCardAndGroupRemoveAddresses(t *testing.T) {
	db := testDashboardDB(t)
	h := &DashboardHandler{DB: db}
	group := database.DashboardGroup{DashboardID: 1, UserID: 33, Title: "Mine"}
	if err := db.Create(&group).Error; err != nil {
		t.Fatal(err)
	}
	body := `{"title":"NAS","kind":"link","addresses":[{"scope":"lan","url":"http://10.1.1.1"}]}`
	path := "/groups/" + strconv.Itoa(int(group.ID)) + "/cards"
	w := callCardRoute(t, 33, http.MethodPost, "/groups/:id/cards", path, body, h.CreateCard)
	if w.Code != 201 {
		t.Fatalf("create failed: %d %s", w.Code, w.Body.String())
	}
	var card database.DashboardCard
	db.Where("group_id = ?", group.ID).First(&card)
	w = callCardRoute(t, 33, http.MethodDelete, "/cards/:cardId", "/cards/"+strconv.Itoa(int(card.ID)), "", h.DeleteCard)
	if w.Code != 204 {
		t.Fatalf("delete failed: %d %s", w.Code, w.Body.String())
	}
	var count int64
	db.Model(&database.DashboardCardAddress{}).Where("card_id = ?", card.ID).Count(&count)
	if count != 0 {
		t.Fatalf("addresses left after card delete: %d", count)
	}
	// Recreate a card, then delete the whole group.
	w = callCardRoute(t, 33, http.MethodPost, "/groups/:id/cards", path, body, h.CreateCard)
	if w.Code != 201 {
		t.Fatalf("create failed: %d %s", w.Code, w.Body.String())
	}
	var second database.DashboardCard
	db.Where("group_id = ?", group.ID).First(&second)
	w = callCardRoute(t, 33, http.MethodDelete, "/groups/:id", "/groups/"+strconv.Itoa(int(group.ID)), "", h.DeleteGroup)
	if w.Code != 204 {
		t.Fatalf("group delete failed: %d %s", w.Code, w.Body.String())
	}
	db.Model(&database.DashboardCardAddress{}).Where("card_id = ?", second.ID).Count(&count)
	if count != 0 {
		t.Fatalf("addresses left after group delete: %d", count)
	}
}

func TestDashboardGetHydratesLegacyAddresses(t *testing.T) {
	db := testDashboardDB(t)
	h := &DashboardHandler{DB: db}
	d := database.Dashboard{UserID: 34, Name: "工作台"}
	if err := db.Create(&d).Error; err != nil {
		t.Fatal(err)
	}
	group := database.DashboardGroup{DashboardID: d.ID, UserID: 34, Title: "常用"}
	if err := db.Create(&group).Error; err != nil {
		t.Fatal(err)
	}
	// A card created before addresses exist (like one produced by the importer).
	if err := db.Create(&database.DashboardCard{GroupID: group.ID, UserID: 34, Title: "Legacy", URL: "https://legacy.example", URLLan: "http://192.168.0.2", Kind: "link", Size: "1x1"}).Error; err != nil {
		t.Fatal(err)
	}
	w := callDashboard(t, db, 34, http.MethodGet, "/dashboard", "", h.Get)
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var payload struct {
		Data struct {
			Groups []struct {
				Cards []struct {
					Addresses []database.DashboardCardAddress `json:"addresses"`
				} `json:"cards"`
			} `json:"groups"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Data.Groups) != 1 || len(payload.Data.Groups[0].Cards) != 1 {
		t.Fatalf("unexpected payload: %s", w.Body.String())
	}
	addresses := payload.Data.Groups[0].Cards[0].Addresses
	if len(addresses) != 2 || addresses[0].Scope != "default" || addresses[1].Scope != "lan" {
		t.Fatalf("legacy addresses not synthesized: %+v", addresses)
	}
	if addresses[0].Label != "" || addresses[1].Label != "" {
		t.Fatalf("legacy addresses copied the scope name into the label: %+v", addresses)
	}
}

func TestCardAddressKeepsBlankLabel(t *testing.T) {
	db := testDashboardDB(t)
	h := &DashboardHandler{DB: db}
	group := database.DashboardGroup{DashboardID: 1, UserID: 37, Title: "Mine"}
	if err := db.Create(&group).Error; err != nil {
		t.Fatal(err)
	}
	body := `{"title":"NAS","kind":"link","addresses":[{"scope":"default","url":"https://one.example"}]}`
	w := callCardRoute(t, 37, http.MethodPost, "/groups/:id/cards", "/groups/"+strconv.Itoa(int(group.ID))+"/cards", body, h.CreateCard)
	if w.Code != 201 {
		t.Fatalf("expected created, got %d: %s", w.Code, w.Body.String())
	}
	var card database.DashboardCard
	if err := db.Where("group_id = ?", group.ID).First(&card).Error; err != nil {
		t.Fatal(err)
	}
	var addresses []database.DashboardCardAddress
	if err := db.Where("card_id = ?", card.ID).Find(&addresses).Error; err != nil {
		t.Fatal(err)
	}
	if len(addresses) != 1 || addresses[0].Label != "" {
		t.Fatalf("blank label was replaced: %+v", addresses)
	}
}

func callRulesRoute(t *testing.T, uid uint, method, body string, fn func(*gin.Context)) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Handle(method, "/network-rules", func(c *gin.Context) { c.Set("user_id", uid); fn(c) })
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(method, "/network-rules", bytes.NewBufferString(body)))
	return w
}

func TestNetworkRulesReplaceAndValidate(t *testing.T) {
	db := testDashboardDB(t)
	h := &NetworkRulesHandler{DB: db}
	body := `{"rules":[
		{"pattern":"*.home.arpa","target_scope":"lan","enabled":true},
		{"pattern":"panel.example.com","target_scope":"wan"},
		{"pattern":"office.example.com","target_scope":"Office"}]}`
	w := callRulesRoute(t, 35, http.MethodPut, body, h.Replace)
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	w = callRulesRoute(t, 35, http.MethodGet, "", h.List)
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var payload struct {
		Data []database.NetworkRule `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Data) != 3 || payload.Data[0].Pattern != "*.home.arpa" || payload.Data[0].TargetScope != "lan" || payload.Data[2].TargetScope != "office" || payload.Data[2].SortOrder != 2 {
		t.Fatalf("unexpected rules: %+v", payload.Data)
	}
	// Another user sees nothing and cannot overwrite the first user's rules.
	w = callRulesRoute(t, 36, http.MethodGet, "", h.List)
	if strings.Contains(w.Body.String(), "home.arpa") {
		t.Fatalf("network rules leaked across users: %s", w.Body.String())
	}
	// Invalid rules are rejected as a whole.
	tooMany := make([]string, 51)
	for i := range tooMany {
		tooMany[i] = `{"pattern":"a.lan","target_scope":"lan"}`
	}
	for name, invalid := range map[string]string{
		"blank pattern": `{"rules":[{"pattern":"  ","target_scope":"lan"}]}`,
		"slash pattern": `{"rules":[{"pattern":"a/b","target_scope":"lan"}]}`,
		"unsafe scope":  `{"rules":[{"pattern":"nas.lan","target_scope":"../x"}]}`,
		"too many":      `{"rules":[` + strings.Join(tooMany, ",") + `]}`,
	} {
		w = callRulesRoute(t, 35, http.MethodPut, invalid, h.Replace)
		if w.Code != 400 {
			t.Fatalf("%s: expected 400, got %d: %s", name, w.Code, w.Body.String())
		}
	}
	var count int64
	db.Model(&database.NetworkRule{}).Where("user_id = ?", 35).Count(&count)
	if count != 3 {
		t.Fatalf("invalid replacement changed stored rules: %d", count)
	}
	// Replacing with an empty list clears the rules.
	w = callRulesRoute(t, 35, http.MethodPut, `{"rules":[]}`, h.Replace)
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	db.Model(&database.NetworkRule{}).Where("user_id = ?", 35).Count(&count)
	if count != 0 {
		t.Fatalf("rules not cleared: %d", count)
	}
}

func rulesTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(db); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestEnsureAdminFromEnvCreatesOnlyFirstUser(t *testing.T) {
	db := rulesTestDB(t)
	cfg := config.Config{AdminUsername: "Admin@Example.com", AdminPassword: "correct-horse-battery"}
	created, err := EnsureAdminFromEnv(db, cfg)
	if err != nil || !created {
		t.Fatalf("expected admin creation, got created=%v err=%v", created, err)
	}
	var user database.User
	if err := db.Where("email = ?", "admin@example.com").First(&user).Error; err != nil {
		t.Fatal(err)
	}
	if !security.VerifyPassword(user.PasswordHash, cfg.AdminPassword) {
		t.Fatal("admin password hash does not verify")
	}
	var links int64
	db.Model(&database.UserRole{}).Joins("JOIN roles ON roles.id = user_roles.role_id").Where("user_roles.user_id = ? AND roles.code = ?", user.ID, "admin").Count(&links)
	if links != 1 {
		t.Fatalf("admin role not assigned, links=%d", links)
	}
	// A second boot with another address must not create or replace a user.
	created, err = EnsureAdminFromEnv(db, config.Config{AdminUsername: "other@example.com", AdminPassword: "another-long-password"})
	if err != nil || created {
		t.Fatalf("expected no-op on initialized database, got created=%v err=%v", created, err)
	}
	var users int64
	db.Model(&database.User{}).Count(&users)
	if users != 1 {
		t.Fatalf("expected exactly one user, got %d", users)
	}
	if _, err := EnsureAdminFromEnv(db, config.Config{AdminUsername: "only@example.com"}); err == nil {
		t.Fatal("expected incomplete environment to fail")
	}
}

// 回归测试：SQLite 开启外键（线上 DSN 带 _pragma=foreign_keys(1)）时，
// 删除带地址的卡片必须先删 dashboard_card_addresses 再删 dashboard_cards。
func TestDeleteCardWithAddressesUnderForeignKeyConstraint(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared&_pragma=foreign_keys(1)"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&database.Dashboard{}, &database.DashboardGroup{}, &database.DashboardCard{}, &database.DashboardCardAddress{}); err != nil {
		t.Fatal(err)
	}
	var fks []struct {
		Table string
	}
	if err := db.Raw("PRAGMA foreign_key_list(dashboard_card_addresses)").Scan(&fks).Error; err != nil {
		t.Fatal(err)
	}
	if len(fks) == 0 {
		t.Fatal("expected foreign key from dashboard_card_addresses to dashboard_cards")
	}
	h := &DashboardHandler{DB: db}
	dashboard := database.Dashboard{UserID: 41, Name: "Main"}
	if err := db.Create(&dashboard).Error; err != nil {
		t.Fatal(err)
	}
	group := database.DashboardGroup{DashboardID: dashboard.ID, UserID: 41, Title: "Mine"}
	if err := db.Create(&group).Error; err != nil {
		t.Fatal(err)
	}
	card := database.DashboardCard{GroupID: group.ID, UserID: 41, Title: "NAS", URL: "https://nas.example", Kind: "link", Size: "1x1"}
	if err := db.Create(&card).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&database.DashboardCardAddress{CardID: card.ID, UserID: 41, Scope: "default", URL: "https://nas.example"}).Error; err != nil {
		t.Fatal(err)
	}
	w := callCardRoute(t, 41, http.MethodDelete, "/cards/:cardId", "/cards/"+strconv.Itoa(int(card.ID)), "", h.DeleteCard)
	if w.Code != 204 {
		t.Fatalf("delete failed: %d %s", w.Code, w.Body.String())
	}
	var cards, addresses int64
	db.Model(&database.DashboardCard{}).Where("id = ?", card.ID).Count(&cards)
	db.Model(&database.DashboardCardAddress{}).Where("card_id = ?", card.ID).Count(&addresses)
	if cards != 0 || addresses != 0 {
		t.Fatalf("expected card and addresses removed, cards=%d addresses=%d", cards, addresses)
	}
}
