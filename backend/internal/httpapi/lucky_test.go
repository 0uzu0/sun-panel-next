package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"gorm.io/gorm"
)

func testLuckyDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := testDashboardDB(t)
	if err := db.AutoMigrate(&database.SystemSetting{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func luckyRuleJSON(frontend, backend, remark string) string {
	body := `{"ret":0,"ruleList":[{"RuleKey":"r1","Enable":true,"ListenPort":443,"EnableTLS":true,"DefaultProxy":{"Key":"sub1","Remark":"` + remark + `","WebServiceType":"reverseproxy","Enable":true,"Domains":["` + frontend + `"],"Locations":["` + backend + `"]}}]}`
	return body
}

func luckyTestServer(t *testing.T, body func() string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/webservice/rules" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("openToken") != "token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		io.WriteString(w, body())
	}))
}

func decodeLuckySync(t *testing.T, raw []byte) luckySyncResult {
	t.Helper()
	var env struct {
		Data luckySyncResult `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("decode sync response: %v: %s", err, raw)
	}
	return env.Data
}

func TestLuckyConfigValidationAndSyncLifecycle(t *testing.T) {
	db := testLuckyDB(t)
	h := &LuckyHandler{DB: db}
	var mu sync.Mutex
	ruleBody := luckyRuleJSON("nas.example.com", "192.168.1.10:5000", "NAS")
	srv := luckyTestServer(t, func() string {
		mu.Lock()
		defer mu.Unlock()
		return ruleBody
	})
	defer srv.Close()

	w := callDashboard(t, db, 7, http.MethodPatch, "/config", `{"base_url":"ftp://bad"}`, h.UpdateConfig)
	if w.Code != http.StatusBadRequest || !containsString(w.Body.String(), "invalid_lucky_base_url") {
		t.Fatalf("expected invalid base url, got %d: %s", w.Code, w.Body.String())
	}

	cfgBody := `{"enabled":true,"auto_sync":false,"auto_sync_interval_minutes":30,"base_url":"` + srv.URL + `","open_token":"token"}`
	w = callDashboard(t, db, 7, http.MethodPatch, "/config", cfgBody, h.UpdateConfig)
	if w.Code != http.StatusOK {
		t.Fatalf("expected config saved, got %d: %s", w.Code, w.Body.String())
	}

	w = callDashboard(t, db, 7, http.MethodPost, "/sync", `{}`, h.Sync)
	if w.Code != http.StatusOK {
		t.Fatalf("expected sync ok, got %d: %s", w.Code, w.Body.String())
	}
	result := decodeLuckySync(t, w.Body.Bytes())
	if result.Created != 1 || result.Updated != 0 || result.MarkedMissing != 0 {
		t.Fatalf("unexpected first sync result: %+v", result)
	}
	var card database.DashboardCard
	if err := db.Where("lucky_rule_id = ?", "r1:sub1").First(&card).Error; err != nil {
		t.Fatal(err)
	}
	if card.Title != "NAS" || card.URL != "https://nas.example.com:443" || card.URLLan != "http://192.168.1.10:5000" || card.URLWan != card.URL {
		t.Fatalf("unexpected card fields: %+v", card)
	}
	var addresses []database.DashboardCardAddress
	if err := db.Where("card_id = ?", card.ID).Order("sort_order asc").Find(&addresses).Error; err != nil {
		t.Fatal(err)
	}
	if len(addresses) != 3 || addresses[0].Scope != "default" || addresses[1].Scope != "lan" || addresses[2].Scope != "wan" {
		t.Fatalf("unexpected addresses: %+v", addresses)
	}

	// Second sync with unchanged rules must not create or update anything.
	w = callDashboard(t, db, 7, http.MethodPost, "/sync", `{}`, h.Sync)
	result = decodeLuckySync(t, w.Body.Bytes())
	if result.Created != 0 || result.Updated != 0 {
		t.Fatalf("sync should be idempotent: %+v", result)
	}

	// Backend change updates the card and its lan address row.
	mu.Lock()
	ruleBody = luckyRuleJSON("nas.example.com", "192.168.1.20:5000", "NAS")
	mu.Unlock()
	w = callDashboard(t, db, 7, http.MethodPost, "/sync", `{}`, h.Sync)
	result = decodeLuckySync(t, w.Body.Bytes())
	if result.Updated != 1 || result.Created != 0 {
		t.Fatalf("expected one updated card: %+v", result)
	}
	if err := db.First(&card, card.ID).Error; err != nil {
		t.Fatal(err)
	}
	if card.URLLan != "http://192.168.1.20:5000" {
		t.Fatalf("card lan not updated: %+v", card)
	}

	// Rule disappears: the card is flagged missing, not deleted.
	mu.Lock()
	ruleBody = `{"ret":0,"ruleList":[]}`
	mu.Unlock()
	w = callDashboard(t, db, 7, http.MethodPost, "/sync", `{}`, h.Sync)
	result = decodeLuckySync(t, w.Body.Bytes())
	if result.MarkedMissing != 1 {
		t.Fatalf("expected one missing card: %+v", result)
	}
	if err := db.First(&card, card.ID).Error; err != nil || !card.LuckyMissing {
		t.Fatalf("card should be flagged missing: %+v err=%v", card, err)
	}
	w = callDashboard(t, db, 7, http.MethodGet, "/missing-cards", "", h.MissingCards)
	if w.Code != http.StatusOK || !containsString(w.Body.String(), `"rule_id":"r1:sub1"`) {
		t.Fatalf("unexpected missing cards: %d: %s", w.Code, w.Body.String())
	}

	// Rule returns: missing flag clears on the next sync.
	mu.Lock()
	ruleBody = luckyRuleJSON("nas.example.com", "192.168.1.20:5000", "NAS")
	mu.Unlock()
	w = callDashboard(t, db, 7, http.MethodPost, "/sync", `{}`, h.Sync)
	result = decodeLuckySync(t, w.Body.Bytes())
	if result.Updated != 1 || result.Created != 0 {
		t.Fatalf("expected missing card restored: %+v", result)
	}
	if err := db.First(&card, card.ID).Error; err != nil || card.LuckyMissing {
		t.Fatalf("missing flag should clear: %+v err=%v", card, err)
	}
}

func TestLuckyDeleteRecordsSkippedRuleAndRestoreRecreates(t *testing.T) {
	db := testLuckyDB(t)
	h := &LuckyHandler{DB: db}
	ruleBody := luckyRuleJSON("nas.example.com", "192.168.1.10:5000", "NAS")
	srv := luckyTestServer(t, func() string { return ruleBody })
	defer srv.Close()
	cfgBody := `{"enabled":true,"base_url":"` + srv.URL + `","open_token":"token"}`
	if w := callDashboard(t, db, 8, http.MethodPatch, "/config", cfgBody, h.UpdateConfig); w.Code != http.StatusOK {
		t.Fatalf("config save failed: %d: %s", w.Code, w.Body.String())
	}
	if w := callDashboard(t, db, 8, http.MethodPost, "/sync", `{}`, h.Sync); w.Code != http.StatusOK {
		t.Fatalf("sync failed: %d: %s", w.Code, w.Body.String())
	}
	var card database.DashboardCard
	if err := db.Where("lucky_rule_id = ?", "r1:sub1").First(&card).Error; err != nil {
		t.Fatal(err)
	}

	dashboard := &DashboardHandler{DB: db}
	w := callDashboard(t, db, 8, http.MethodDelete, "/cards/"+strconv.Itoa(int(card.ID)), "", dashboard.DeleteCard)
	if w.Code != http.StatusNoContent {
		t.Fatalf("expected delete 204, got %d: %s", w.Code, w.Body.String())
	}
	cfg, err := loadLuckyConfig(db)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.DeletedRuleIDs) != 1 || cfg.DeletedRuleIDs[0] != "r1:sub1" {
		t.Fatalf("deleted rule not recorded: %+v", cfg.DeletedRuleIDs)
	}

	// The rule still exists in Lucky, but the deleted card must stay deleted.
	w = callDashboard(t, db, 8, http.MethodPost, "/sync", `{}`, h.Sync)
	result := decodeLuckySync(t, w.Body.Bytes())
	if result.Skipped != 1 || result.Created != 0 {
		t.Fatalf("expected skipped rule, got %+v", result)
	}
	var count int64
	db.Model(&database.DashboardCard{}).Where("user_id = ?", 8).Count(&count)
	if count != 0 {
		t.Fatalf("card was recreated unexpectedly, count=%d", count)
	}

	// Restoring skipped rules clears the list and recreates the card.
	w = callDashboard(t, db, 8, http.MethodPost, "/sync", `{"restore_skipped":true}`, h.Sync)
	result = decodeLuckySync(t, w.Body.Bytes())
	if result.Created != 1 {
		t.Fatalf("expected recreated card, got %+v", result)
	}
	cfg, _ = loadLuckyConfig(db)
	if len(cfg.DeletedRuleIDs) != 0 {
		t.Fatalf("deleted rule list should be cleared: %+v", cfg.DeletedRuleIDs)
	}
}

func TestLuckyDeleteMissingOnlyRemovesFlaggedCards(t *testing.T) {
	db := testLuckyDB(t)
	h := &LuckyHandler{DB: db}
	ruleBody := luckyRuleJSON("nas.example.com", "192.168.1.10:5000", "NAS")
	srv := luckyTestServer(t, func() string { return ruleBody })
	defer srv.Close()
	cfgBody := `{"enabled":true,"base_url":"` + srv.URL + `","open_token":"token"}`
	if w := callDashboard(t, db, 9, http.MethodPatch, "/config", cfgBody, h.UpdateConfig); w.Code != http.StatusOK {
		t.Fatalf("config save failed: %d: %s", w.Code, w.Body.String())
	}
	if w := callDashboard(t, db, 9, http.MethodPost, "/sync", `{}`, h.Sync); w.Code != http.StatusOK {
		t.Fatalf("sync failed: %d: %s", w.Code, w.Body.String())
	}
	var card database.DashboardCard
	if err := db.Where("lucky_rule_id = ?", "r1:sub1").First(&card).Error; err != nil {
		t.Fatal(err)
	}
	// A card that is not missing must not be deleted by the cleanup endpoint.
	w := callDashboard(t, db, 9, http.MethodDelete, "/missing-cards", `{"ids":[`+strconv.Itoa(int(card.ID))+`]}`, h.DeleteMissing)
	if w.Code != http.StatusOK || !containsString(w.Body.String(), `"deleted":0`) {
		t.Fatalf("expected nothing deleted, got %d: %s", w.Code, w.Body.String())
	}
	db.Model(&database.DashboardCard{}).Where("id = ?", card.ID).Update("lucky_missing", true)
	w = callDashboard(t, db, 9, http.MethodDelete, "/missing-cards", `{"ids":[`+strconv.Itoa(int(card.ID))+`]}`, h.DeleteMissing)
	if w.Code != http.StatusOK || !containsString(w.Body.String(), `"deleted":1`) {
		t.Fatalf("expected one deleted, got %d: %s", w.Code, w.Body.String())
	}
	cfg, _ := loadLuckyConfig(db)
	if len(cfg.DeletedRuleIDs) != 0 {
		t.Fatalf("cleanup should not record a deleted rule: %+v", cfg.DeletedRuleIDs)
	}
}

func TestLuckySyncRequiresEnabledAndCompleteConfig(t *testing.T) {
	db := testLuckyDB(t)
	h := &LuckyHandler{DB: db}
	w := callDashboard(t, db, 10, http.MethodPost, "/sync", `{}`, h.Sync)
	if w.Code != http.StatusBadRequest || !containsString(w.Body.String(), "lucky_disabled") {
		t.Fatalf("expected disabled error, got %d: %s", w.Code, w.Body.String())
	}
	if err := saveLuckyConfig(db, luckyConfig{Enabled: true}); err != nil {
		t.Fatal(err)
	}
	w = callDashboard(t, db, 10, http.MethodPost, "/sync", `{}`, h.Sync)
	if w.Code != http.StatusBadRequest || !containsString(w.Body.String(), "lucky_config_incomplete") {
		t.Fatalf("expected incomplete config error, got %d: %s", w.Code, w.Body.String())
	}
}

func containsString(body, want string) bool {
	return strings.Contains(body, want)
}
