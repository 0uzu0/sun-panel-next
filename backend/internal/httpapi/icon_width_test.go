package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/0uzu0/sun-panel-next/backend/internal/database"
)

// An uploaded icon is stored as "icon:..." or as the served asset URL. The asset
// URL is about 90 characters, so a 32-character column and binding limit used to
// reject every saved card that used an uploaded icon.
func TestCardIconAcceptsUploadedAssetURL(t *testing.T) {
	db := testDashboardDB(t)
	h := &DashboardHandler{DB: db}
	group := database.DashboardGroup{DashboardID: 1, UserID: 51, Title: "Mine"}
	if err := db.Create(&group).Error; err != nil {
		t.Fatal(err)
	}
	iconURL := "/api/v1/uploads/icons/" + strings.Repeat("a", 64) + ".png"
	body := `{"title":"NAS","kind":"link","url":"https://nas.example","icon":"` + iconURL + `"}`
	path := "/groups/" + strconv.Itoa(int(group.ID)) + "/cards"
	w := callCardRoute(t, 51, http.MethodPost, "/groups/:id/cards", path, body, h.CreateCard)
	if w.Code != http.StatusCreated {
		t.Fatalf("expected created, got %d: %s", w.Code, w.Body.String())
	}
	var card database.DashboardCard
	if err := db.Where("group_id = ?", group.ID).First(&card).Error; err != nil {
		t.Fatal(err)
	}
	if card.Icon != iconURL {
		t.Fatalf("icon not stored verbatim: got %q", card.Icon)
	}

	over := `{"title":"NAS","kind":"link","url":"https://nas.example","icon":"` + strings.Repeat("x", 513) + `"}`
	w = callCardRoute(t, 51, http.MethodPost, "/groups/:id/cards", path, over, h.CreateCard)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for an oversized icon, got %d: %s", w.Code, w.Body.String())
	}
}
