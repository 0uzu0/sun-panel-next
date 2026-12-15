package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/0uzu0/sun-panel-next/backend/internal/database"
)

func (e *microAppTestEnv) do(t *testing.T, method, target, body string, user int) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if user > 0 {
		request.Header.Set("X-Test-User", strconv.Itoa(user))
	}
	recorder := httptest.NewRecorder()
	e.engine.ServeHTTP(recorder, request)
	return recorder
}

func (e *microAppTestEnv) uploadPackage(t *testing.T, fields map[string]any) uint {
	t.Helper()
	recorder := e.upload(t, microAppPackageFiles(t, fields))
	if recorder.Code != http.StatusCreated {
		t.Fatalf("upload status = %d (body %s)", recorder.Code, recorder.Body.String())
	}
	created, ok := decodeMicroAppBody(t, recorder)["data"].(map[string]any)
	if !ok {
		t.Fatalf("upload response has no data object: %s", recorder.Body.String())
	}
	return uint(created["id"].(float64))
}

func (e *microAppTestEnv) install(t *testing.T, packageID uint, user int) {
	t.Helper()
	if err := e.db.Create(&database.MicroAppInstallation{UserID: uint(user), PackageID: packageID, Enabled: true}).Error; err != nil {
		t.Fatal(err)
	}
}

func microAppURL(packageID uint, suffix string) string {
	return "/api/v1/micro-apps/" + strconv.FormatUint(uint64(packageID), 10) + suffix
}

func TestMicroAppManifestV2UploadDefaultsAndEcho(t *testing.T) {
	env := newMicroAppTestEnv(t)
	// A v1 manifest still uploads and echoes the v1 surface defaults.
	v1ID := env.uploadPackage(t, map[string]any{"key": "legacy-app"})
	listed := env.get(t, "/api/v1/micro-apps")
	rows := decodeMicroAppBody(t, listed)["data"].([]any)
	legacy := rows[0].(map[string]any)
	if legacy["manifest_version"].(float64) != 1 {
		t.Fatalf("legacy manifest_version = %v, want 1", legacy["manifest_version"])
	}
	if forms, ok := legacy["forms"].([]any); !ok || len(forms) != 1 || forms[0] != "widget" {
		t.Fatalf("legacy forms = %v, want [widget]", legacy["forms"])
	}
	if sizes, ok := legacy["sizes"].([]any); !ok || len(sizes) != 1 {
		t.Fatalf("legacy sizes = %v, want the single declared size", legacy["sizes"])
	}

	// A v2 manifest keeps its multi-surface declaration and settings schema.
	v2ID := env.uploadPackage(t, map[string]any{
		"key":              "rich-app",
		"manifest_version": 2,
		"forms":            []string{"widget", "page"},
		"size":             "2x2",
		"sizes":            []string{"2x2", "2x4"},
		"settings": []map[string]any{
			{"key": "color", "label": "Accent", "type": "string", "default": "blue"},
			{"key": "density", "label": "Density", "type": "select", "default": "cozy", "options": []string{"compact", "cozy"}},
			{"key": "clock", "label": "Show clock", "type": "boolean", "default": true},
		},
	})
	if v2ID == 0 || v2ID == v1ID {
		t.Fatalf("unexpected package ids v1=%d v2=%d", v1ID, v2ID)
	}
	listed = env.get(t, "/api/v1/micro-apps")
	rows = decodeMicroAppBody(t, listed)["data"].([]any)
	rich := rows[1].(map[string]any)
	if rich["manifest_version"].(float64) != 2 {
		t.Fatalf("rich manifest_version = %v, want 2", rich["manifest_version"])
	}
	if forms := rich["forms"].([]any); len(forms) != 2 || forms[1] != "page" {
		t.Fatalf("rich forms = %v, want [widget page]", rich["forms"])
	}
	if sizes := rich["sizes"].([]any); len(sizes) != 2 || sizes[1] != "2x4" {
		t.Fatalf("rich sizes = %v, want [2x2 2x4]", rich["sizes"])
	}
	if settings := rich["settings"].([]any); len(settings) != 3 {
		t.Fatalf("rich settings = %v, want 3 entries", rich["settings"])
	}
}

func TestMicroAppManifestV2Validation(t *testing.T) {
	env := newMicroAppTestEnv(t)
	cases := []struct {
		name   string
		fields map[string]any
	}{
		{"unsupported version", map[string]any{"manifest_version": 3}},
		{"v1 with forms", map[string]any{"forms": []string{"page"}}},
		{"unknown form", map[string]any{"manifest_version": 2, "forms": []string{"sidebar"}}},
		{"too many forms", map[string]any{"manifest_version": 2, "forms": []string{"widget", "page", "page"}}},
		{"unknown size", map[string]any{"manifest_version": 2, "sizes": []string{"2x2", "9x9"}}},
		{"size missing primary", map[string]any{"manifest_version": 2, "size": "2x2", "sizes": []string{"3x3"}}},
		{"bad setting key", map[string]any{"manifest_version": 2, "settings": []map[string]any{{"key": "Bad Key", "label": "x", "type": "string", "default": "a"}}}},
		{"duplicate setting", map[string]any{"manifest_version": 2, "settings": []map[string]any{
			{"key": "color", "label": "x", "type": "string", "default": "a"},
			{"key": "color", "label": "y", "type": "string", "default": "b"},
		}}},
		{"bad default type", map[string]any{"manifest_version": 2, "settings": []map[string]any{{"key": "color", "label": "x", "type": "number", "default": "blue"}}}},
		{"select default not listed", map[string]any{"manifest_version": 2, "settings": []map[string]any{{"key": "density", "label": "x", "type": "select", "default": "wide", "options": []string{"compact"}}}}},
		{"select without options", map[string]any{"manifest_version": 2, "settings": []map[string]any{{"key": "density", "label": "x", "type": "select", "default": "compact"}}}},
		{"unknown setting type", map[string]any{"manifest_version": 2, "settings": []map[string]any{{"key": "color", "label": "x", "type": "color", "default": "#fff"}}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			requireMicroAppError(t, env.upload(t, microAppPackageFiles(t, tc.fields)), http.StatusBadRequest, "invalid_micro_app_manifest")
		})
	}
}

func TestMicroAppPlatformRequiresInstallAndPermission(t *testing.T) {
	env := newMicroAppTestEnv(t)
	noPerm := env.uploadPackage(t, map[string]any{"key": "no-perm"})
	// Not installed at all: every platform call is refused.
	requireMicroAppError(t, env.do(t, http.MethodGet, microAppURL(noPerm, "/data"), "", 1), http.StatusForbidden, "micro_app_not_installed")
	requireMicroAppError(t, env.do(t, http.MethodPut, microAppURL(noPerm, "/data/theme"), `{"value":"dark"}`, 1), http.StatusForbidden, "micro_app_not_installed")

	env.install(t, noPerm, 1)
	// Installed, but the package never declared the capability.
	requireMicroAppError(t, env.do(t, http.MethodGet, microAppURL(noPerm, "/data"), "", 1), http.StatusForbidden, "micro_app_permission_denied")
	requireMicroAppError(t, env.do(t, http.MethodGet, microAppURL(noPerm, "/platform/notes"), "", 1), http.StatusForbidden, "micro_app_permission_denied")
	requireMicroAppError(t, env.do(t, http.MethodGet, microAppURL(noPerm, "/platform/dashboard"), "", 1), http.StatusForbidden, "micro_app_permission_denied")
	// Settings need no capability: a package reads its own schema.
	if recorder := env.do(t, http.MethodGet, microAppURL(noPerm, "/settings"), "", 1); recorder.Code != http.StatusOK {
		t.Fatalf("settings status = %d (body %s)", recorder.Code, recorder.Body.String())
	}
	// A disabled installation is treated like a missing one.
	if err := env.db.Model(&database.MicroAppInstallation{}).Where("user_id = ? AND package_id = ?", 1, noPerm).Update("enabled", false).Error; err != nil {
		t.Fatal(err)
	}
	requireMicroAppError(t, env.do(t, http.MethodGet, microAppURL(noPerm, "/settings"), "", 1), http.StatusForbidden, "micro_app_not_installed")
	// Malformed and unknown ids stay distinguishable.
	requireMicroAppError(t, env.do(t, http.MethodGet, "/api/v1/micro-apps/abc/data", "", 1), http.StatusBadRequest, "invalid_micro_app_id")
	requireMicroAppError(t, env.do(t, http.MethodGet, "/api/v1/micro-apps/999/data", "", 1), http.StatusNotFound, "micro_app_not_found")
}

func TestMicroAppPlatformDataIsolationAndCaps(t *testing.T) {
	env := newMicroAppTestEnv(t)
	store := env.uploadPackage(t, map[string]any{"key": "store-a", "permissions": []string{"micro_app.storage"}})
	other := env.uploadPackage(t, map[string]any{"key": "store-b", "permissions": []string{"micro_app.storage"}})
	env.install(t, store, 1)
	env.install(t, store, 2)
	env.install(t, other, 1)

	set := env.do(t, http.MethodPut, microAppURL(store, "/data/theme"), `{"value":{"mode":"dark","size":14}}`, 1)
	if set.Code != http.StatusOK {
		t.Fatalf("set status = %d (body %s)", set.Code, set.Body.String())
	}
	// Raw JSON keeps its type instead of being double-encoded as a string.
	list := env.do(t, http.MethodGet, microAppURL(store, "/data"), "", 1)
	if list.Code != http.StatusOK {
		t.Fatalf("list status = %d (body %s)", list.Code, list.Body.String())
	}
	data := decodeMicroAppBody(t, list)["data"].(map[string]any)
	value, ok := data["theme"].(map[string]any)
	if !ok || value["mode"] != "dark" || value["size"].(float64) != 14 {
		t.Fatalf("stored value = %#v, want the JSON object back", data["theme"])
	}
	// Another user of the same package sees nothing.
	otherUser := env.do(t, http.MethodGet, microAppURL(store, "/data"), "", 2)
	if rows := decodeMicroAppBody(t, otherUser)["data"].(map[string]any); len(rows) != 0 {
		t.Fatalf("user 2 sees %v, want empty storage", rows)
	}
	// A different package cannot read package A's keys even for the same user.
	otherPackage := env.do(t, http.MethodGet, microAppURL(other, "/data"), "", 1)
	if rows := decodeMicroAppBody(t, otherPackage)["data"].(map[string]any); len(rows) != 0 {
		t.Fatalf("package B sees %v, want empty storage", rows)
	}

	// Key validation, size cap, per-user key cap and delete semantics.
	requireMicroAppError(t, env.do(t, http.MethodPut, microAppURL(store, "/data/BadKey"), `{"value":1}`, 1), http.StatusBadRequest, "invalid_micro_app_data_key")
	requireMicroAppError(t, env.do(t, http.MethodPut, microAppURL(store, "/data/theme"), `{"value":`, 1), http.StatusBadRequest, "invalid_request")
	large := `{"value":"` + strings.Repeat("a", microAppDataValueMax) + `"}`
	requireMicroAppError(t, env.do(t, http.MethodPut, microAppURL(store, "/data/large"), large, 1), http.StatusRequestEntityTooLarge, "micro_app_data_too_large")
	if err := env.do(t, http.MethodPut, microAppURL(store, "/data/large"), large, 1); err.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized value must not be stored")
	}
	var stored int64
	env.db.Model(&database.MicroAppData{}).Where("`key` = ?", "large").Count(&stored)
	if stored != 0 {
		t.Fatalf("oversized value leaked into storage")
	}
	for i := 1; i < microAppDataKeyMax; i++ {
		key := "k" + strconv.Itoa(i)
		if recorder := env.do(t, http.MethodPut, microAppURL(store, "/data/"+key), `{"value":1}`, 1); recorder.Code != http.StatusOK {
			t.Fatalf("key %s status = %d (body %s)", key, recorder.Code, recorder.Body.String())
		}
	}
	requireMicroAppError(t, env.do(t, http.MethodPut, microAppURL(store, "/data/overflow"), `{"value":1}`, 1), http.StatusConflict, "micro_app_data_limit")
	// Updating an existing key is still allowed at the cap.
	if recorder := env.do(t, http.MethodPut, microAppURL(store, "/data/theme"), `{"value":"changed"}`, 1); recorder.Code != http.StatusOK {
		t.Fatalf("update at cap status = %d (body %s)", recorder.Code, recorder.Body.String())
	}

	if recorder := env.do(t, http.MethodDelete, microAppURL(store, "/data/theme"), "", 1); recorder.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d (body %s)", recorder.Code, recorder.Body.String())
	}
	requireMicroAppError(t, env.do(t, http.MethodDelete, microAppURL(store, "/data/theme"), "", 1), http.StatusNotFound, "micro_app_data_not_found")
}

func TestMicroAppPlatformSettingsAndPlatformReads(t *testing.T) {
	env := newMicroAppTestEnv(t)
	pkg := env.uploadPackage(t, map[string]any{
		"key":              "settings-app",
		"manifest_version": 2,
		"permissions":      []string{"notes.read", "dashboard.read"},
		"settings": []map[string]any{
			{"key": "accent", "label": "Accent", "type": "string", "default": "blue"},
			{"key": "density", "label": "Density", "type": "select", "default": "cozy", "options": []string{"compact", "cozy"}},
			{"key": "clock", "label": "Show clock", "type": "boolean", "default": true},
		},
	})
	env.install(t, pkg, 1)

	// Defaults fill every schema key before anyone overrides them.
	settings := env.do(t, http.MethodGet, microAppURL(pkg, "/settings"), "", 1)
	if settings.Code != http.StatusOK {
		t.Fatalf("settings status = %d (body %s)", settings.Code, settings.Body.String())
	}
	payload := decodeMicroAppBody(t, settings)["data"].(map[string]any)
	values := payload["values"].(map[string]any)
	if values["accent"] != "blue" || values["density"] != "cozy" || values["clock"] != true {
		t.Fatalf("default values = %v", values)
	}
	if schema := payload["schema"].([]any); len(schema) != 3 {
		t.Fatalf("settings schema = %v, want 3 entries", schema)
	}

	// Overrides are validated against type and select options.
	requireMicroAppError(t, env.do(t, http.MethodPut, microAppURL(pkg, "/settings"), `{"values":{"unknown":1}}`, 1), http.StatusBadRequest, "invalid_micro_app_setting")
	requireMicroAppError(t, env.do(t, http.MethodPut, microAppURL(pkg, "/settings"), `{"values":{"density":"wide"}}`, 1), http.StatusBadRequest, "invalid_micro_app_setting")
	requireMicroAppError(t, env.do(t, http.MethodPut, microAppURL(pkg, "/settings"), `{"values":{"clock":"yes"}}`, 1), http.StatusBadRequest, "invalid_micro_app_setting")
	requireMicroAppError(t, env.do(t, http.MethodPut, microAppURL(pkg, "/settings"), `{"values":{}}`, 1), http.StatusBadRequest, "invalid_request")
	if recorder := env.do(t, http.MethodPut, microAppURL(pkg, "/settings"), `{"values":{"density":"compact","clock":false}}`, 1); recorder.Code != http.StatusOK {
		t.Fatalf("update status = %d (body %s)", recorder.Code, recorder.Body.String())
	}
	settings = env.do(t, http.MethodGet, microAppURL(pkg, "/settings"), "", 1)
	values = decodeMicroAppBody(t, settings)["data"].(map[string]any)["values"].(map[string]any)
	if values["density"] != "compact" || values["clock"] != false || values["accent"] != "blue" {
		t.Fatalf("merged values = %v", values)
	}
	// The list view shows the same effective values to the host page.
	listed := env.get(t, "/api/v1/micro-apps")
	row := decodeMicroAppBody(t, listed)["data"].([]any)[0].(map[string]any)
	if row["settings_values"].(map[string]any)["density"] != "compact" {
		t.Fatalf("list settings_values = %v", row["settings_values"])
	}
	// Another user still gets the defaults.
	env.install(t, pkg, 2)
	settings2 := env.do(t, http.MethodGet, microAppURL(pkg, "/settings"), "", 2)
	if values = decodeMicroAppBody(t, settings2)["data"].(map[string]any)["values"].(map[string]any); values["density"] != "cozy" {
		t.Fatalf("user 2 values = %v, want defaults", values)
	}

	// Platform reads return only the caller's own notes and dashboard.
	env.db.Create(&database.QuickNote{UserID: 1, Title: "mine", Content: "secret"})
	env.db.Create(&database.QuickNote{UserID: 2, Title: "theirs", Content: "other"})
	dashboard := database.Dashboard{UserID: 1, Name: "Main"}
	if err := env.db.Create(&dashboard).Error; err != nil {
		t.Fatal(err)
	}
	group := database.DashboardGroup{DashboardID: dashboard.ID, UserID: 1, Title: "Group"}
	if err := env.db.Create(&group).Error; err != nil {
		t.Fatal(err)
	}
	if err := env.db.Create(&database.DashboardCard{GroupID: group.ID, UserID: 1, Title: "Card", URL: "https://example.com"}).Error; err != nil {
		t.Fatal(err)
	}

	notes := env.do(t, http.MethodGet, microAppURL(pkg, "/platform/notes"), "", 1)
	if notes.Code != http.StatusOK {
		t.Fatalf("notes status = %d (body %s)", notes.Code, notes.Body.String())
	}
	noteRows := decodeMicroAppBody(t, notes)["data"].([]any)
	if len(noteRows) != 1 || noteRows[0].(map[string]any)["title"] != "mine" {
		t.Fatalf("notes = %v, want only user 1's note", noteRows)
	}
	board := env.do(t, http.MethodGet, microAppURL(pkg, "/platform/dashboard"), "", 1)
	if board.Code != http.StatusOK {
		t.Fatalf("dashboard status = %d (body %s)", board.Code, board.Body.String())
	}
	boardData := decodeMicroAppBody(t, board)["data"].(map[string]any)
	groups, ok := boardData["groups"].([]any)
	if !ok || len(groups) != 1 {
		t.Fatalf("dashboard groups = %v", boardData)
	}
	cards := groups[0].(map[string]any)["cards"].([]any)
	if len(cards) != 1 || cards[0].(map[string]any)["title"] != "Card" {
		t.Fatalf("dashboard cards = %v", cards)
	}
	// A user without a dashboard gets an empty list instead of an error.
	empty := env.do(t, http.MethodGet, microAppURL(pkg, "/platform/dashboard"), "", 2)
	if empty.Code != http.StatusOK {
		t.Fatalf("empty dashboard status = %d (body %s)", empty.Code, empty.Body.String())
	}
	if groups, ok := decodeMicroAppBody(t, empty)["data"].(map[string]any)["groups"].([]any); !ok || len(groups) != 0 {
		t.Fatalf("empty dashboard groups = %s", empty.Body.String())
	}
}

func TestMicroAppSDKIsServedWithoutSession(t *testing.T) {
	env := newMicroAppTestEnv(t)
	recorder := httptest.NewRecorder()
	env.engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/micro-apps/sdk.js", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("sdk status = %d, want 200", recorder.Code)
	}
	if contentType := recorder.Header().Get("Content-Type"); !strings.Contains(contentType, "javascript") {
		t.Fatalf("sdk content type = %q", contentType)
	}
	body := recorder.Body.String()
	for _, want := range []string{"window.sunPanel", "sun-panel-app", "sun-panel-host", "storage", "settings", "dashboard", "notes"} {
		if !strings.Contains(body, want) {
			t.Fatalf("sdk is missing %q", want)
		}
	}
	if !strings.Contains(body, "postMessage") {
		t.Fatal("sdk must talk to the host through postMessage")
	}
}
