package httpapi

import (
	"net/http"
	"strconv"
	"testing"

	"github.com/0uzu0/sun-panel-next/backend/internal/database"
)

// TestMicroAppWidgetCards covers the rules for micro app cards on a dashboard:
// a card must point at an enabled package the user installed, it takes the
// package size by default, and uninstalling the app drops that user's cards.
func TestMicroAppWidgetCards(t *testing.T) {
	env := newMicroAppTestEnv(t)
	micro := &MicroAppHandler{DB: env.db, StorageDir: env.dir}
	dash := &DashboardHandler{DB: env.db}
	env.engine.POST("/api/v1/dashboard/groups/:id/cards", dash.CreateCard)
	env.engine.DELETE("/api/v1/micro-apps/:id/installation", micro.Uninstall)

	pkgID := env.uploadPackage(t, map[string]any{"key": "widget-app", "size": "2x2"})
	group := database.DashboardGroup{DashboardID: 1, UserID: 1, Title: "g"}
	if err := env.db.Create(&group).Error; err != nil {
		t.Fatal(err)
	}
	createURL := "/api/v1/dashboard/groups/" + strconv.FormatUint(uint64(group.ID), 10) + "/cards"
	cardBody := `{"title":"w","kind":"micro_app","micro_app_id":` + strconv.FormatUint(uint64(pkgID), 10) + `}`

	// Not installed yet: the widget is refused with the stable error code.
	recorder := env.do(t, http.MethodPost, createURL, cardBody, 1)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("create without install status = %d (body %s)", recorder.Code, recorder.Body.String())
	}
	if payload := decodeMicroAppBody(t, recorder); payload["error"] != "micro_app_not_installed" {
		t.Fatalf("create without install error = %v", payload["error"])
	}

	env.install(t, pkgID, 1)
	recorder = env.do(t, http.MethodPost, createURL, cardBody, 1)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("create status = %d (body %s)", recorder.Code, recorder.Body.String())
	}
	card, ok := decodeMicroAppBody(t, recorder)["data"].(map[string]any)
	if !ok {
		t.Fatalf("create response has no data object: %s", recorder.Body.String())
	}
	if card["kind"] != "micro_app" || card["micro_app_id"].(float64) != float64(pkgID) {
		t.Fatalf("created card kind=%v micro_app_id=%v", card["kind"], card["micro_app_id"])
	}
	if card["size"] != "2x2" || card["url"] != "" {
		t.Fatalf("created card size=%v url=%v, want the package size and no url", card["size"], card["url"])
	}

	// A second user with their own installation keeps their card on uninstall.
	env.install(t, pkgID, 2)
	group2 := database.DashboardGroup{DashboardID: 1, UserID: 2, Title: "g"}
	if err := env.db.Create(&group2).Error; err != nil {
		t.Fatal(err)
	}
	recorder = env.do(t, http.MethodPost, "/api/v1/dashboard/groups/"+strconv.FormatUint(uint64(group2.ID), 10)+"/cards", cardBody, 2)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("second user create status = %d (body %s)", recorder.Code, recorder.Body.String())
	}

	recorder = env.do(t, http.MethodDelete, microAppURL(pkgID, "/installation"), "", 1)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("uninstall status = %d (body %s)", recorder.Code, recorder.Body.String())
	}
	var remaining []database.DashboardCard
	if err := env.db.Where("kind = ? AND micro_app_id = ?", "micro_app", pkgID).Find(&remaining).Error; err != nil {
		t.Fatal(err)
	}
	if len(remaining) != 1 || remaining[0].UserID != 2 {
		t.Fatalf("remaining micro app cards = %+v, want only user 2's", remaining)
	}

	// After uninstall the same request is refused again.
	recorder = env.do(t, http.MethodPost, createURL, cardBody, 1)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("create after uninstall status = %d (body %s)", recorder.Code, recorder.Body.String())
	}
}
