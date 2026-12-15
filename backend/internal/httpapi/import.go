package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const (
	// importBookmarksFileLimit is the largest bookmarks.html we accept; the body
	// limit leaves room for the multipart envelope around an 8 MiB file.
	importBookmarksFileLimit = 8 << 20
	importBookmarksBodyLimit = importBookmarksFileLimit + (1 << 20)
	importV1BodyLimit        = 4 << 20
	importMaxGroups          = 500
	importMaxCards           = 5000
	importUnfiledGroupTitle  = "书签栏"
	importV1GroupTitle       = "V1 导入"
	importTooLargeError      = "import is too large"
	importGroupTitleLimit    = 100
	importCardTitleLimit     = 120
	importCardDescLimit      = 500
	importIconLimit          = 512
)

// ImportHandler serves the data import endpoints. Every import runs in a single
// transaction so a rejected or failed import never leaves half a dashboard
// behind.
type ImportHandler struct{ DB *gorm.DB }

// NewImportHandler builds the import handler wired by the router.
func NewImportHandler(db *gorm.DB) *ImportHandler { return &ImportHandler{DB: db} }

type importSummary struct {
	GroupsCreated int `json:"groups_created"`
	CardsCreated  int `json:"cards_created"`
	Skipped       int `json:"skipped"`
}

// importLink is one validated card candidate before it is written.
type importLink struct {
	Title       string
	URL         string
	Description string
	Icon        string
}

// importGroupPayload is one dashboard group with its already validated links.
type importGroupPayload struct {
	Title string
	Links []importLink
}

// importItem is the tolerant shape of a legacy Sun-Panel V1 bookmark entry. The
// same struct accepts name/title, url/href/link, desc/description and
// icon/logo spellings, so callers do not have to normalise their export first.
type importItem struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	URL         string `json:"url"`
	Href        string `json:"href"`
	Link        string `json:"link"`
	Desc        string `json:"desc"`
	Description string `json:"description"`
	Icon        string `json:"icon"`
	Logo        string `json:"logo"`
}

func (i importItem) title() string       { return firstImportString(i.Name, i.Title) }
func (i importItem) target() string      { return firstImportString(i.URL, i.Href, i.Link) }
func (i importItem) description() string { return firstImportString(i.Desc, i.Description) }
func (i importItem) iconValue() string   { return firstImportString(i.Icon, i.Logo) }

func firstImportString(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// Bookmarks imports a Chrome/Edge/Firefox "bookmarks.html" export.
func (h *ImportHandler) Bookmarks(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, importBookmarksBodyLimit)
	header, err := c.FormFile("file")
	if err != nil {
		if isBodyTooLarge(err) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "file_too_large"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_bookmark_file"})
		return
	}
	if header.Size <= 0 || header.Size > importBookmarksFileLimit {
		c.JSON(http.StatusBadRequest, gin.H{"error": "file_too_large"})
		return
	}
	file, err := header.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_bookmark_file"})
		return
	}
	defer file.Close()
	source, err := io.ReadAll(io.LimitReader(file, importBookmarksFileLimit+1))
	if err != nil {
		if isBodyTooLarge(err) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "file_too_large"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_bookmark_file"})
		return
	}
	if len(source) > importBookmarksFileLimit {
		c.JSON(http.StatusBadRequest, gin.H{"error": "file_too_large"})
		return
	}

	groups := parseBookmarksHTML(source)
	groupCount, linkCount := 0, 0
	for _, group := range groups {
		linkCount += len(group.Links)
		if len(group.Links) > 0 {
			groupCount++
		}
	}
	if linkCount > importMaxCards || groupCount > importMaxGroups {
		c.JSON(http.StatusBadRequest, gin.H{"error": importTooLargeError})
		return
	}

	prepared, skipped := prepareImportGroups(groups)
	summary, err := h.applyImport(c.GetUint("user_id"), prepared)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "import_failed"})
		return
	}
	summary.Skipped += skipped
	if !auditOK(c, h.DB, "import.bookmarks", fmt.Sprintf("groups=%d,cards=%d,skipped=%d", summary.GroupsCreated, summary.CardsCreated, summary.Skipped)) {
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"groups_created": summary.GroupsCreated,
		"cards_created":  summary.CardsCreated,
		"skipped":        summary.Skipped,
	})
}

// V1 imports a legacy Sun-Panel V1 JSON export.
func (h *ImportHandler) V1(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, importV1BodyLimit)
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		if isBodyTooLarge(err) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "request_too_large"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
		return
	}
	if len(body) > importV1BodyLimit {
		c.JSON(http.StatusBadRequest, gin.H{"error": "request_too_large"})
		return
	}
	items, err := decodeV1Items(body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
		return
	}
	if len(items) > importMaxCards {
		c.JSON(http.StatusBadRequest, gin.H{"error": importTooLargeError})
		return
	}
	links := make([]importLink, 0, len(items))
	for _, item := range items {
		icon := item.iconValue()
		if utf8.RuneCountInString(icon) > importIconLimit {
			// V1 logos are frequently data URIs; the card icon column holds an
			// icon name or an uploaded icon URL, so an oversized value is
			// dropped instead of truncated.
			icon = ""
		}
		links = append(links, importLink{Title: item.title(), URL: item.target(), Description: item.description(), Icon: icon})
	}
	prepared, skipped := prepareImportGroups([]importGroupPayload{{Title: importV1GroupTitle, Links: links}})
	summary, err := h.applyImport(c.GetUint("user_id"), prepared)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "import_failed"})
		return
	}
	summary.Skipped += skipped
	if !auditOK(c, h.DB, "import.v1", fmt.Sprintf("groups=%d,cards=%d,skipped=%d", summary.GroupsCreated, summary.CardsCreated, summary.Skipped)) {
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"groups_created": summary.GroupsCreated,
		"cards_created":  summary.CardsCreated,
		"skipped":        summary.Skipped,
	})
}

// prepareImportGroups validates, normalises and de-duplicates the candidates of
// every group, dropping groups that end up without any card. The returned count
// is the number of skipped candidates.
func prepareImportGroups(groups []importGroupPayload) ([]importGroupPayload, int) {
	prepared := make([]importGroupPayload, 0, len(groups))
	skipped := 0
	for _, group := range groups {
		seen := make(map[string]bool, len(group.Links))
		links := make([]importLink, 0, len(group.Links))
		for _, link := range group.Links {
			normalised, ok := normaliseImportURL(link.URL)
			if !ok {
				skipped++
				continue
			}
			key := importURLKey(normalised)
			if seen[key] {
				skipped++
				continue
			}
			title := truncateImportText(strings.TrimSpace(link.Title), importCardTitleLimit)
			if title == "" {
				title = truncateImportText(importHostFallback(normalised), importCardTitleLimit)
			}
			if title == "" {
				skipped++
				continue
			}
			seen[key] = true
			links = append(links, importLink{
				Title:       title,
				URL:         normalised,
				Description: truncateImportText(strings.TrimSpace(link.Description), importCardDescLimit),
				Icon:        link.Icon,
			})
		}
		if len(links) == 0 {
			continue
		}
		prepared = append(prepared, importGroupPayload{Title: group.Title, Links: links})
	}
	return prepared, skipped
}

// applyImport writes every prepared group and its cards for the user in one
// transaction, reusing groups that already carry the same title.
func (h *ImportHandler) applyImport(uid uint, groups []importGroupPayload) (importSummary, error) {
	summary := importSummary{}
	err := h.DB.Transaction(func(tx *gorm.DB) error {
		dashboard, err := ensureImportDashboard(tx, uid)
		if err != nil {
			return err
		}
		var existingGroups int64
		if err := tx.Model(&database.DashboardGroup{}).
			Where("dashboard_id = ? AND user_id = ?", dashboard.ID, uid).
			Count(&existingGroups).Error; err != nil {
			return err
		}
		nextGroupOrder := int(existingGroups)
		for _, group := range groups {
			if len(group.Links) == 0 {
				continue
			}
			title := truncateImportText(strings.TrimSpace(group.Title), importGroupTitleLimit)
			if title == "" {
				continue
			}
			target := database.DashboardGroup{}
			err := tx.Where("dashboard_id = ? AND user_id = ? AND title = ?", dashboard.ID, uid, title).First(&target).Error
			switch {
			case errors.Is(err, gorm.ErrRecordNotFound):
				target = database.DashboardGroup{DashboardID: dashboard.ID, UserID: uid, Title: title, SortOrder: nextGroupOrder}
				nextGroupOrder++
				if err := tx.Create(&target).Error; err != nil {
					return err
				}
				summary.GroupsCreated++
			case err != nil:
				return err
			}
			// Load the URLs already stored in the group so re-importing the same
			// export appends nothing twice.
			var existingCards []database.DashboardCard
			if err := tx.Model(&database.DashboardCard{}).
				Where("group_id = ? AND user_id = ?", target.ID, uid).
				Select("url").Find(&existingCards).Error; err != nil {
				return err
			}
			stored := make(map[string]bool, len(existingCards))
			for _, card := range existingCards {
				stored[importURLKey(card.URL)] = true
			}
			nextCardOrder := len(existingCards)
			for _, link := range group.Links {
				key := importURLKey(link.URL)
				if stored[key] {
					summary.Skipped++
					continue
				}
				card := database.DashboardCard{
					GroupID:     target.ID,
					UserID:      uid,
					Title:       truncateImportText(link.Title, importCardTitleLimit),
					URL:         link.URL,
					Description: truncateImportText(link.Description, importCardDescLimit),
					Icon:        link.Icon,
					Kind:        "link",
					Size:        "1x1",
					SortOrder:   nextCardOrder,
				}
				if card.Title == "" {
					card.Title = truncateImportText(importHostFallback(link.URL), importCardTitleLimit)
				}
				if card.Title == "" {
					summary.Skipped++
					continue
				}
				if err := tx.Create(&card).Error; err != nil {
					return err
				}
				stored[key] = true
				nextCardOrder++
				summary.CardsCreated++
			}
		}
		return nil
	})
	return summary, err
}

func ensureImportDashboard(tx *gorm.DB, uid uint) (database.Dashboard, error) {
	var dashboard database.Dashboard
	err := tx.Where("user_id = ?", uid).Order("id asc").First(&dashboard).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		dashboard = database.Dashboard{UserID: uid, Name: "我的工作台"}
		if err := tx.Create(&dashboard).Error; err != nil {
			return dashboard, err
		}
		return dashboard, nil
	}
	return dashboard, err
}

// normaliseImportURL applies the same rule as the dashboard card endpoint:
// only absolute http(s) URLs with a host are accepted. The stored form keeps
// the fragment, while de-duplication ignores it.
func normaliseImportURL(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", false
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" || parsed.Host == "" {
		return "", false
	}
	parsed.Scheme = scheme
	parsed.Host = strings.ToLower(parsed.Host)
	normalised := parsed.String()
	// validCardURL is the dashboard card rule; check it on the fragment-free
	// form because it parses the value as a request URI.
	if !validCardURL("link", scheme+"://"+parsed.Host+parsed.RequestURI()) {
		return "", false
	}
	return normalised, true
}

// importURLKey builds the de-duplication key of a normalised URL: scheme and
// host are case insensitive, the fragment never matters and a trailing slash on
// an empty path is not significant.
func importURLKey(normalised string) string {
	parsed, err := url.Parse(normalised)
	if err != nil {
		return normalised
	}
	key := strings.ToLower(parsed.Scheme) + "://" + strings.ToLower(parsed.Host) + strings.TrimSuffix(parsed.EscapedPath(), "/")
	if parsed.RawQuery != "" {
		key += "?" + parsed.RawQuery
	}
	return key
}

func importHostFallback(normalised string) string {
	parsed, err := url.Parse(normalised)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(parsed.Hostname())
}

func truncateImportText(value string, limit int) string {
	if utf8.RuneCountInString(value) <= limit {
		return value
	}
	return string([]rune(value)[:limit])
}

func isBodyTooLarge(err error) bool {
	var maxBytes *http.MaxBytesError
	return errors.As(err, &maxBytes)
}

// decodeV1Items accepts the three documented legacy shapes plus the usual
// nested variants: {"items":[...]}, {"data":[...]}, a bare array, and
// {"data":{"items":[...]}}.
func decodeV1Items(body []byte) ([]importItem, error) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return nil, errors.New("empty import body")
	}
	switch trimmed[0] {
	case '[':
		var items []importItem
		if err := json.Unmarshal(trimmed, &items); err != nil {
			return nil, err
		}
		return items, nil
	case '{':
		var envelope struct {
			Items     []importItem    `json:"items"`
			Bookmarks []importItem    `json:"bookmarks"`
			List      []importItem    `json:"list"`
			Data      json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(trimmed, &envelope); err != nil {
			return nil, err
		}
		if envelope.Items != nil {
			return envelope.Items, nil
		}
		if envelope.Bookmarks != nil {
			return envelope.Bookmarks, nil
		}
		if envelope.List != nil {
			return envelope.List, nil
		}
		inner := bytes.TrimSpace(envelope.Data)
		if len(inner) > 0 && (inner[0] == '[' || inner[0] == '{') {
			return decodeV1Items(inner)
		}
	}
	return nil, errors.New("unsupported import shape")
}

// bookmarkFolderFrame tracks an open <H3> folder. depth is the <DL> nesting
// level the <H3> was declared at, top is the top-level folder it belongs to.
type bookmarkFolderFrame struct {
	depth int
	top   string
}

// parseBookmarksHTML reads a Netscape bookmarks export with a tolerant
// hand-written scanner: it only understands <DL>, <H3> and <A>, ignores every
// other tag and never fails on malformed markup. Each top-level folder becomes
// one group (nested subfolders are flattened into their top-level ancestor),
// and links outside any folder land in 书签栏.
func parseBookmarksHTML(source []byte) []importGroupPayload {
	text := string(source)
	groups := make([]importGroupPayload, 0, 8)
	positions := make(map[string]int, 8)
	group := func(title string) *importGroupPayload {
		if index, ok := positions[title]; ok {
			return &groups[index]
		}
		positions[title] = len(groups)
		groups = append(groups, importGroupPayload{Title: title})
		return &groups[len(groups)-1]
	}

	depth := 0
	var stack []bookmarkFolderFrame
	for i := 0; i < len(text); {
		if text[i] != '<' {
			i++
			continue
		}
		if strings.HasPrefix(text[i:], "<!--") {
			end := strings.Index(text[i+4:], "-->")
			if end < 0 {
				break
			}
			i += 4 + end + 3
			continue
		}
		nameStart := i + 1
		closing := false
		if nameStart < len(text) {
			switch text[nameStart] {
			case '/':
				closing = true
				nameStart++
			case '!', '?':
				i = skipPastByte(text, nameStart, '>')
				continue
			}
		}
		name, afterName := readImportTagName(text, nameStart)
		if name == "" {
			i++
			continue
		}
		attributes, afterTag, _ := readImportAttributes(text, afterName)
		switch strings.ToLower(name) {
		case "dl":
			if closing {
				if depth > 0 {
					depth--
				}
				for len(stack) > 0 && stack[len(stack)-1].depth >= depth {
					stack = stack[:len(stack)-1]
				}
			} else {
				depth++
			}
			i = afterTag
		case "h3":
			body, after := readImportElementText(text, afterTag, "h3")
			i = after
			title := cleanImportText(body)
			if closing || title == "" {
				continue
			}
			for len(stack) > 0 && stack[len(stack)-1].depth >= depth {
				stack = stack[:len(stack)-1]
			}
			top := title
			if len(stack) > 0 {
				top = stack[len(stack)-1].top
			}
			stack = append(stack, bookmarkFolderFrame{depth: depth, top: top})
			group(title)
		case "a":
			body, after := readImportElementText(text, afterTag, "a")
			i = after
			if closing {
				continue
			}
			// Links without a usable href are kept so they are reported as skipped
			// instead of silently disappearing from the counters.
			href := strings.TrimSpace(attributes["href"])
			top := ""
			for j := len(stack) - 1; j >= 0; j-- {
				if stack[j].depth < depth {
					top = stack[j].top
					break
				}
			}
			if top == "" {
				top = importUnfiledGroupTitle
			}
			target := group(top)
			target.Links = append(target.Links, importLink{Title: cleanImportText(body), URL: href})
		default:
			i = afterTag
		}
	}
	return groups
}

func skipPastByte(text string, pos int, ch byte) int {
	if pos >= len(text) {
		return len(text)
	}
	if index := strings.IndexByte(text[pos:], ch); index >= 0 {
		return pos + index + 1
	}
	return len(text)
}

func readImportTagName(text string, pos int) (string, int) {
	start := pos
	for pos < len(text) {
		switch text[pos] {
		case '>', '/', ' ', '\t', '\r', '\n', '\f':
			return text[start:pos], pos
		}
		pos++
	}
	return text[start:pos], pos
}

func readImportAttributes(text string, pos int) (map[string]string, int, bool) {
	attributes := make(map[string]string, 4)
	for pos < len(text) {
		for pos < len(text) && isImportSpace(text[pos]) {
			pos++
		}
		if pos >= len(text) {
			break
		}
		if text[pos] == '>' {
			return attributes, pos + 1, false
		}
		if text[pos] == '/' {
			if pos+1 < len(text) && text[pos+1] == '>' {
				return attributes, pos + 2, true
			}
			pos++
			continue
		}
		start := pos
		for pos < len(text) && !isImportSpace(text[pos]) && text[pos] != '=' && text[pos] != '>' && text[pos] != '/' {
			pos++
		}
		if start == pos {
			// Not a name, not a terminator: skip the byte so the scan advances.
			pos++
			continue
		}
		name := strings.ToLower(text[start:pos])
		for pos < len(text) && isImportSpace(text[pos]) {
			pos++
		}
		if pos >= len(text) || text[pos] != '=' {
			if _, exists := attributes[name]; !exists {
				attributes[name] = ""
			}
			continue
		}
		pos++
		for pos < len(text) && isImportSpace(text[pos]) {
			pos++
		}
		if pos >= len(text) {
			break
		}
		var value string
		if text[pos] == '"' || text[pos] == '\'' {
			quote := text[pos]
			pos++
			start = pos
			for pos < len(text) && text[pos] != quote {
				pos++
			}
			value = text[start:pos]
			if pos < len(text) {
				pos++
			}
		} else {
			start = pos
			for pos < len(text) && !isImportSpace(text[pos]) && text[pos] != '>' {
				pos++
			}
			value = text[start:pos]
		}
		if _, exists := attributes[name]; !exists {
			attributes[name] = html.UnescapeString(value)
		}
	}
	return attributes, pos, false
}

// readImportElementText returns the raw inner text of an element and the
// position right after its closing tag. The close tag search is bounded so a
// malformed export cannot turn the parse quadratic.
func readImportElementText(text string, pos int, tag string) (string, int) {
	if pos > len(text) {
		pos = len(text)
	}
	windowEnd := pos + 4096
	if windowEnd > len(text) {
		windowEnd = len(text)
	}
	if index := indexImportFold(text[pos:windowEnd], "</"+tag); index >= 0 {
		return text[pos : pos+index], skipPastByte(text, pos+index, '>')
	}
	if index := strings.IndexByte(text[pos:], '<'); index >= 0 {
		return text[pos : pos+index], pos + index
	}
	return text[pos:], len(text)
}

func indexImportFold(haystack, needle string) int {
	if needle == "" {
		return 0
	}
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if matchImportFold(haystack[i:i+len(needle)], needle) {
			return i
		}
	}
	return -1
}

func matchImportFold(left, right string) bool {
	for i := 0; i < len(right); i++ {
		a, b := left[i], right[i]
		if 'A' <= a && a <= 'Z' {
			a += 'a' - 'A'
		}
		if 'A' <= b && b <= 'Z' {
			b += 'a' - 'A'
		}
		if a != b {
			return false
		}
	}
	return true
}

func isImportSpace(ch byte) bool {
	return ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' || ch == '\f'
}

// cleanImportText drops any nested markup, decodes HTML entities and collapses
// whitespace, so a folder or link title is usable as a card title verbatim.
func cleanImportText(raw string) string {
	var builder strings.Builder
	for i := 0; i < len(raw); {
		if raw[i] == '<' {
			end := strings.IndexByte(raw[i:], '>')
			if end < 0 {
				break
			}
			i += end + 1
			continue
		}
		builder.WriteByte(raw[i])
		i++
	}
	return strings.Join(strings.Fields(html.UnescapeString(builder.String())), " ")
}
