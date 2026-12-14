package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

const importBookmarksExport = `<!DOCTYPE NETSCAPE-Bookmark-file-1>
<!-- This is an automatically generated file. -->
<META HTTP-EQUIV="Content-Type" CONTENT="text/html; charset=UTF-8">
<TITLE>Bookmarks</TITLE>
<H1>Bookmarks</H1>
<DL><p>
    <DT><H3 ADD_DATE="1700000000" LAST_MODIFIED="1700000001" PERSONAL_TOOLBAR_FOLDER="true">Bookmarks bar</H3>
    <DL><p>
        <DT><A HREF="https://github.com/explore" ADD_DATE="1700000002" ICON="data:image/png;base64,iVBORw0KGgo=">GitHub Explore</A>
        <DT><A HREF="https://go.dev/doc/?q=1&amp;lang=en">Go &amp; docs</A>
        <DT><A HREF="javascript:alert(1)">Bad javascript</A>
        <DT><A HREF="https://github.com/explore">GitHub Explore duplicate</A>
        <DT><A HREF="mailto:someone@example.com">Mail someone</A>
        <DT><H3>Nested dev</H3>
        <DL><p>
            <DT><A HREF="https://pkg.go.dev/">pkg.go.dev</A>
        </DL><p>
    </DL><p>
    <DT><H3>Reading</H3>
    <DL><p>
        <DT><A HREF="https://news.ycombinator.com/">Hacker News</A>
    </DL><p>
    <DT><A HREF="https://example.org/top">Top level link</A>
</DL><p>
`

func importTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	name := strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())
	db, err := gorm.Open(sqlite.Open("file:"+name+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(db); err != nil {
		t.Fatal(err)
	}
	return db
}

func importSeedUser(t *testing.T, db *gorm.DB, email string, dashboardWrite bool) database.User {
	t.Helper()
	user := database.User{Email: email, DisplayName: "Import User", PasswordHash: "hash", Status: "active"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	if dashboardWrite {
		var role database.Role
		if err := db.Where("code = ?", "user").First(&role).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&database.UserRole{UserID: user.ID, RoleID: role.ID}).Error; err != nil {
			t.Fatal(err)
		}
	}
	return user
}

func importRouter(db *gorm.DB, uid uint) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	handler := &ImportHandler{DB: db}
	scoped := router.Group("/api/v1", func(c *gin.Context) { c.Set("user_id", uid) })
	scoped.POST("/import/bookmarks", RequirePermission(db, "dashboard.write"), handler.Bookmarks)
	scoped.POST("/import/v1", RequirePermission(db, "dashboard.write"), handler.V1)
	return router
}

func importBookmarksRequest(t *testing.T, content string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "bookmarks.html")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/v1/import/bookmarks", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	return request
}

func importJSONRequest(t *testing.T, body string) *http.Request {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/import/v1", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	return request
}

func importSummaryOf(t *testing.T, recorder *httptest.ResponseRecorder) importSummary {
	t.Helper()
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", recorder.Code, recorder.Body.String())
	}
	var summary importSummary
	if err := json.Unmarshal(recorder.Body.Bytes(), &summary); err != nil {
		t.Fatalf("decode import summary: %v (%s)", err, recorder.Body.String())
	}
	return summary
}

func importGroupTitles(t *testing.T, db *gorm.DB, uid uint) []string {
	t.Helper()
	var groups []database.DashboardGroup
	if err := db.Where("user_id = ?", uid).Order("sort_order asc, id asc").Find(&groups).Error; err != nil {
		t.Fatal(err)
	}
	titles := make([]string, 0, len(groups))
	for _, group := range groups {
		titles = append(titles, group.Title)
	}
	return titles
}

func importCardsInGroup(t *testing.T, db *gorm.DB, uid uint, title string) []database.DashboardCard {
	t.Helper()
	var group database.DashboardGroup
	if err := db.Where("user_id = ? AND title = ?", uid, title).First(&group).Error; err != nil {
		t.Fatalf("group %q not found: %v", title, err)
	}
	var cards []database.DashboardCard
	if err := db.Where("group_id = ? AND user_id = ?", group.ID, uid).Order("sort_order asc, id asc").Find(&cards).Error; err != nil {
		t.Fatal(err)
	}
	return cards
}

func TestImportBookmarksNestedExport(t *testing.T) {
	db := importTestDB(t)
	user := importSeedUser(t, db, "bookmarks@example.test", true)
	router := importRouter(db, user.ID)

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, importBookmarksRequest(t, importBookmarksExport))
	summary := importSummaryOf(t, recorder)
	if summary.GroupsCreated != 3 || summary.CardsCreated != 5 || summary.Skipped != 3 {
		t.Fatalf("unexpected summary %+v (body %s)", summary, recorder.Body.String())
	}

	if titles := importGroupTitles(t, db, user.ID); strings.Join(titles, "|") != "Bookmarks bar|Reading|书签栏" {
		t.Fatalf("unexpected groups %v", titles)
	}
	bar := importCardsInGroup(t, db, user.ID, "Bookmarks bar")
	if len(bar) != 3 {
		t.Fatalf("expected 3 cards in the top-level folder, got %d", len(bar))
	}
	wantTitles := []string{"GitHub Explore", "Go & docs", "pkg.go.dev"}
	wantURLs := []string{"https://github.com/explore", "https://go.dev/doc/?q=1&lang=en", "https://pkg.go.dev/"}
	for i, card := range bar {
		if card.Title != wantTitles[i] || card.URL != wantURLs[i] {
			t.Fatalf("card %d mismatch: %+v", i, card)
		}
		if card.SortOrder != i {
			t.Fatalf("card %d sort order = %d, want %d", i, card.SortOrder, i)
		}
		if card.Kind != "link" || card.Size != "1x1" || card.Icon != "" {
			t.Fatalf("card %d defaults wrong: %+v", i, card)
		}
	}
	reading := importCardsInGroup(t, db, user.ID, "Reading")
	if len(reading) != 1 || reading[0].Title != "Hacker News" || reading[0].SortOrder != 0 {
		t.Fatalf("unexpected reading cards %+v", reading)
	}
	unfiled := importCardsInGroup(t, db, user.ID, "书签栏")
	if len(unfiled) != 1 || unfiled[0].URL != "https://example.org/top" {
		t.Fatalf("unexpected top level cards %+v", unfiled)
	}
	var dashboard database.Dashboard
	if err := db.Where("user_id = ?", user.ID).First(&dashboard).Error; err != nil {
		t.Fatalf("import must create the user dashboard: %v", err)
	}
	var audits int64
	db.Model(&database.AuditEvent{}).Where("user_id = ? AND action = ?", user.ID, "import.bookmarks").Count(&audits)
	if audits != 1 {
		t.Fatalf("expected one import.bookmarks audit event, got %d", audits)
	}
}

func TestImportBookmarksSkipsDuplicatesAndUnsafeSchemes(t *testing.T) {
	db := importTestDB(t)
	user := importSeedUser(t, db, "skip@example.test", true)
	router := importRouter(db, user.ID)
	export := `<DL><p>
<DT><H3>Tools</H3>
<DL><p>
<DT><A HREF="https://example.com/app">App</A>
<DT><A HREF="https://EXAMPLE.com/app/">App again</A>
<DT><A HREF="javascript:alert(1)">js</A>
<DT><A HREF="data:text/html,hi">data</A>
<DT><A HREF="mailto:someone@example.com">mail</A>
<DT><A HREF="/relative">relative</A>
<DT><A HREF="ftp://example.com/file">ftp</A>
<DT><A HREF="">empty href</A>
<DT><A>no href</A>
</DL><p>
</DL><p>`
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, importBookmarksRequest(t, export))
	summary := importSummaryOf(t, recorder)
	if summary.GroupsCreated != 1 || summary.CardsCreated != 1 || summary.Skipped != 8 {
		t.Fatalf("unexpected summary %+v", summary)
	}
	cards := importCardsInGroup(t, db, user.ID, "Tools")
	if len(cards) != 1 || cards[0].Title != "App" {
		t.Fatalf("unexpected cards %+v", cards)
	}
}

func TestImportBookmarksReusesExistingGroup(t *testing.T) {
	db := importTestDB(t)
	user := importSeedUser(t, db, "reuse@example.test", true)
	dashboard := database.Dashboard{UserID: user.ID, Name: "我的工作台"}
	if err := db.Create(&dashboard).Error; err != nil {
		t.Fatal(err)
	}
	group := database.DashboardGroup{DashboardID: dashboard.ID, UserID: user.ID, Title: "Reading"}
	if err := db.Create(&group).Error; err != nil {
		t.Fatal(err)
	}
	existing := database.DashboardCard{GroupID: group.ID, UserID: user.ID, Title: "Existing", URL: "https://existing.example/", Kind: "link", Size: "1x1"}
	if err := db.Create(&existing).Error; err != nil {
		t.Fatal(err)
	}

	router := importRouter(db, user.ID)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, importBookmarksRequest(t, importBookmarksExport))
	summary := importSummaryOf(t, recorder)
	if summary.GroupsCreated != 2 || summary.CardsCreated != 5 {
		t.Fatalf("unexpected summary %+v", summary)
	}
	reading := importCardsInGroup(t, db, user.ID, "Reading")
	if len(reading) != 2 {
		t.Fatalf("existing group must be appended to, got %d cards", len(reading))
	}
	if reading[0].ID != existing.ID || reading[1].SortOrder != 1 {
		t.Fatalf("append must continue the sort order: %+v", reading)
	}
}

func TestImportBookmarksRejectsOversizeFile(t *testing.T) {
	db := importTestDB(t)
	user := importSeedUser(t, db, "big@example.test", true)
	router := importRouter(db, user.ID)
	oversized := "<DL><p>" + strings.Repeat("x", importBookmarksFileLimit) + "</DL><p>"
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, importBookmarksRequest(t, oversized))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("oversized export must be rejected with 400, got %d: %s", recorder.Code, recorder.Body.String())
	}
	if count := len(importGroupTitles(t, db, user.ID)); count != 0 {
		t.Fatalf("rejected import must not create groups, got %d", count)
	}
}

func TestImportBookmarksRejectsTooManyEntries(t *testing.T) {
	db := importTestDB(t)
	user := importSeedUser(t, db, "caps@example.test", true)
	router := importRouter(db, user.ID)

	var links strings.Builder
	links.WriteString("<DL><p><DT><H3>Huge</H3><DL><p>")
	for i := 0; i <= importMaxCards; i++ {
		fmt.Fprintf(&links, `<DT><A HREF="https://example.com/%d">Link %d</A>`, i, i)
	}
	links.WriteString("</DL><p></DL><p>")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, importBookmarksRequest(t, links.String()))
	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), importTooLargeError) {
		t.Fatalf("too many cards must be rejected, got %d: %s", recorder.Code, recorder.Body.String())
	}

	var folders strings.Builder
	folders.WriteString("<DL><p>")
	for i := 0; i <= importMaxGroups; i++ {
		fmt.Fprintf(&folders, `<DT><H3>Folder %d</H3><DL><p><DT><A HREF="https://example.com/%d">Link</A></DL><p>`, i, i)
	}
	folders.WriteString("</DL><p>")
	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, importBookmarksRequest(t, folders.String()))
	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), importTooLargeError) {
		t.Fatalf("too many groups must be rejected, got %d: %s", recorder.Code, recorder.Body.String())
	}
	if count := len(importGroupTitles(t, db, user.ID)); count != 0 {
		t.Fatalf("rejected imports must not create groups, got %d", count)
	}
}

func TestImportV1AcceptsAllShapes(t *testing.T) {
	cases := []struct {
		name        string
		body        string
		wantCards   int
		wantSkipped int
		wantTitle   string
		wantURL     string
		wantDesc    string
		wantIcon    string
	}{
		{
			name:      "items envelope",
			body:      `{"items":[{"name":"Alpha","url":"https://alpha.example/","desc":"First","icon":"mdi:alpha"}]}`,
			wantCards: 1,
			wantTitle: "Alpha",
			wantURL:   "https://alpha.example/",
			wantDesc:  "First",
			wantIcon:  "mdi:alpha",
		},
		{
			name:      "data envelope",
			body:      `{"data":[{"title":"Beta","href":"https://beta.example/x","description":"Second","logo":"mdi:beta"}]}`,
			wantCards: 1,
			wantTitle: "Beta",
			wantURL:   "https://beta.example/x",
			wantDesc:  "Second",
			wantIcon:  "mdi:beta",
		},
		{
			name:        "bare array",
			body:        `[{"name":"Gamma","url":"https://gamma.example"},{"title":"Gamma again","href":"https://gamma.example/"},{"name":"Bad","url":"javascript:alert(1)"}]`,
			wantCards:   1,
			wantSkipped: 2,
			wantTitle:   "Gamma",
			wantURL:     "https://gamma.example",
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			db := importTestDB(t)
			user := importSeedUser(t, db, "v1@example.test", true)
			router := importRouter(db, user.ID)
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, importJSONRequest(t, testCase.body))
			summary := importSummaryOf(t, recorder)
			if summary.GroupsCreated != 1 || summary.CardsCreated != testCase.wantCards || summary.Skipped != testCase.wantSkipped {
				t.Fatalf("unexpected summary %+v", summary)
			}
			if titles := importGroupTitles(t, db, user.ID); len(titles) != 1 || titles[0] != importV1GroupTitle {
				t.Fatalf("unexpected groups %v", titles)
			}
			cards := importCardsInGroup(t, db, user.ID, importV1GroupTitle)
			if len(cards) != testCase.wantCards {
				t.Fatalf("unexpected cards %+v", cards)
			}
			card := cards[0]
			if card.Title != testCase.wantTitle || card.URL != testCase.wantURL {
				t.Fatalf("unexpected card %+v", card)
			}
			if card.Description != testCase.wantDesc || card.Icon != testCase.wantIcon {
				t.Fatalf("unexpected card metadata %+v", card)
			}
			if card.Kind != "link" || card.Size != "1x1" || card.SortOrder != 0 {
				t.Fatalf("unexpected card defaults %+v", card)
			}
			var audits int64
			db.Model(&database.AuditEvent{}).Where("user_id = ? AND action = ?", user.ID, "import.v1").Count(&audits)
			if audits != 1 {
				t.Fatalf("expected one import.v1 audit event, got %d", audits)
			}
		})
	}
}

func TestImportV1ReusesGroupAndSkipsInvalidURLs(t *testing.T) {
	db := importTestDB(t)
	user := importSeedUser(t, db, "v1reuse@example.test", true)
	router := importRouter(db, user.ID)

	first := `{"items":[{"name":"Keep","url":"https://keep.example/"}]}`
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, importJSONRequest(t, first))
	if summary := importSummaryOf(t, recorder); summary.GroupsCreated != 1 || summary.CardsCreated != 1 {
		t.Fatalf("unexpected first summary %+v", summary)
	}

	second := `{"data":[
		{"name":"Keep","url":"https://keep.example"},
		{"name":"Bad scheme","url":"javascript:alert(1)"},
		{"name":"Relative","url":"not-a-url"},
		{"name":"Empty","url":""},
		{"name":"Ftp","href":"ftp://files.example/x"},
		{"name":"Added","href":"https://added.example/y"}
	]}`
	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, importJSONRequest(t, second))
	summary := importSummaryOf(t, recorder)
	// Keep (already stored), javascript:, relative, empty and ftp are skipped.
	if summary.GroupsCreated != 0 || summary.CardsCreated != 1 || summary.Skipped != 5 {
		t.Fatalf("unexpected second summary %+v", summary)
	}
	if titles := importGroupTitles(t, db, user.ID); len(titles) != 1 {
		t.Fatalf("group must be reused, got %v", titles)
	}
	cards := importCardsInGroup(t, db, user.ID, importV1GroupTitle)
	if len(cards) != 2 || cards[0].Title != "Keep" || cards[1].Title != "Added" || cards[1].SortOrder != 1 {
		t.Fatalf("unexpected cards %+v", cards)
	}
}

func TestImportV1RejectsOversizeBody(t *testing.T) {
	db := importTestDB(t)
	user := importSeedUser(t, db, "v1big@example.test", true)
	router := importRouter(db, user.ID)
	body := `{"items":[]}` + strings.Repeat(" ", importV1BodyLimit)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, importJSONRequest(t, body))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("oversized body must be rejected with 400, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestImportV1RejectsUnsupportedShape(t *testing.T) {
	db := importTestDB(t)
	user := importSeedUser(t, db, "v1shape@example.test", true)
	router := importRouter(db, user.ID)
	for _, body := range []string{`{"items":"nope"}`, `"just a string"`, ``, `{`} {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, importJSONRequest(t, body))
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("body %q must be rejected with 400, got %d: %s", body, recorder.Code, recorder.Body.String())
		}
	}
}

func TestImportRequiresDashboardWritePermission(t *testing.T) {
	db := importTestDB(t)
	user := importSeedUser(t, db, "no-permission@example.test", false)
	router := importRouter(db, user.ID)

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, importBookmarksRequest(t, importBookmarksExport))
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("bookmarks import without dashboard.write must be 403, got %d", recorder.Code)
	}
	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, importJSONRequest(t, `{"items":[{"name":"A","url":"https://a.example"}]}`))
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("v1 import without dashboard.write must be 403, got %d", recorder.Code)
	}
	var groups int64
	db.Model(&database.DashboardGroup{}).Where("user_id = ?", user.ID).Count(&groups)
	if groups != 0 {
		t.Fatalf("denied imports must not create groups, got %d", groups)
	}
}
