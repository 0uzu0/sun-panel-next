package httpapi

import (
	"errors"
	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"net/url"
	"regexp"
	"strings"
)

type DashboardHandler struct{ DB *gorm.DB }
type groupInput struct {
	Title string `json:"title" binding:"required,min=1,max=100"`
}
type reorderInput struct {
	OrderedIDs []uint `json:"ordered_ids" binding:"required,min=1"`
}
type moveCardInput struct {
	GroupID  uint `json:"group_id" binding:"required"`
	Position int  `json:"position"`
}
type cardAddressInput struct {
	Label string `json:"label" binding:"omitempty,max=100"`
	Scope string `json:"scope" binding:"omitempty,max=32"`
	URL   string `json:"url" binding:"omitempty,max=2048"`
}
type cardInput struct {
	Title       string `json:"title" binding:"required,min=1,max=120"`
	URL         string `json:"url" binding:"omitempty,max=2048"`
	URLLan      string `json:"url_lan" binding:"omitempty,max=2048"`
	URLWan      string `json:"url_wan" binding:"omitempty,max=2048"`
	Description string `json:"description" binding:"omitempty,max=500"`
	Note        string `json:"note" binding:"omitempty,max=500"`
	Icon        string `json:"icon" binding:"omitempty,max=512"`
	Kind        string `json:"kind" binding:"omitempty,oneof=link note micro_app"`
	Size        string `json:"size" binding:"omitempty,oneof=1x1 2x1 1x2 2x2 2x4 full"`
	MicroAppID  uint   `json:"micro_app_id"`
	IsPublic    bool   `json:"is_public"`
	// Addresses carries every address of a link card. When omitted the legacy
	// url/url_lan/url_wan fields are used, so older clients keep working.
	Addresses []cardAddressInput `json:"addresses" binding:"omitempty,dive"`
}

const maxCardAddresses = 20

var cardScopePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

// microAppWidget checks that a micro app card points at an enabled package the
// user has installed and enabled. It returns the package so the card can use
// the manifest size as a default.
func (h *DashboardHandler) microAppWidget(uid, id uint) (database.MicroAppPackage, string) {
	var pkg database.MicroAppPackage
	if id == 0 {
		return pkg, "invalid_micro_app_id"
	}
	if e := h.DB.Where("id = ? AND enabled = ?", id, true).First(&pkg).Error; e != nil {
		if errors.Is(e, gorm.ErrRecordNotFound) {
			return pkg, "micro_app_not_found"
		}
		return pkg, "micro_apps_load_failed"
	}
	var inst database.MicroAppInstallation
	if e := h.DB.Where("user_id = ? AND package_id = ? AND enabled = ?", uid, id, true).First(&inst).Error; e != nil {
		if errors.Is(e, gorm.ErrRecordNotFound) {
			return pkg, "micro_app_not_installed"
		}
		return pkg, "micro_apps_load_failed"
	}
	return pkg, ""
}

func normalizeCardScope(raw string) string {
	scope := strings.ToLower(strings.TrimSpace(raw))
	if scope == "" {
		return "default"
	}
	return scope
}

// legacyCardAddresses rebuilds the address list for a card that predates the
// card_addresses table (for example a card created by the import handler).
func legacyCardAddresses(card *database.DashboardCard) []database.DashboardCardAddress {
	if len(card.Addresses) > 0 {
		return card.Addresses
	}
	out := make([]database.DashboardCardAddress, 0, 3)
	add := func(scope, raw string) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return
		}
		out = append(out, database.DashboardCardAddress{
			CardID: card.ID, UserID: card.UserID,
			Scope: scope, URL: raw, SortOrder: len(out),
		})
	}
	add("default", card.URL)
	add("lan", card.URLLan)
	add("wan", card.URLWan)
	return out
}

// resolveCardAddresses validates the submitted addresses and returns the rows
// to store plus the legacy url/url_lan/url_wan mirrors. Non-link cards carry no
// addresses.
func resolveCardAddresses(kind string, in cardInput) ([]database.DashboardCardAddress, string, string, string, bool) {
	if kind != "link" {
		return nil, "", "", "", true
	}
	items := in.Addresses
	if items == nil {
		if raw := strings.TrimSpace(in.URL); raw != "" {
			items = append(items, cardAddressInput{Scope: "default", URL: raw})
		}
		if raw := strings.TrimSpace(in.URLLan); raw != "" {
			items = append(items, cardAddressInput{Scope: "lan", URL: raw})
		}
		if raw := strings.TrimSpace(in.URLWan); raw != "" {
			items = append(items, cardAddressInput{Scope: "wan", URL: raw})
		}
	}
	if len(items) == 0 || len(items) > maxCardAddresses {
		return nil, "", "", "", false
	}
	addresses := make([]database.DashboardCardAddress, 0, len(items))
	primary, lan, wan := "", "", ""
	for _, item := range items {
		raw := strings.TrimSpace(item.URL)
		if raw == "" || !validCardURL("link", raw) {
			return nil, "", "", "", false
		}
		scope := normalizeCardScope(item.Scope)
		if !cardScopePattern.MatchString(scope) {
			return nil, "", "", "", false
		}
		label := strings.TrimSpace(item.Label)
		if len([]rune(label)) > 100 {
			return nil, "", "", "", false
		}
		addresses = append(addresses, database.DashboardCardAddress{
			Label: label, Scope: scope, URL: raw, SortOrder: len(addresses),
		})
		switch scope {
		case "default":
			if primary == "" {
				primary = raw
			}
		case "lan":
			if lan == "" {
				lan = raw
			}
		case "wan":
			if wan == "" {
				wan = raw
			}
		}
	}
	if primary == "" {
		primary = addresses[0].URL
	}
	return addresses, primary, lan, wan, true
}

func (h *DashboardHandler) Get(c *gin.Context) {
	uid := c.GetUint("user_id")
	var d database.Dashboard
	err := h.DB.Where("user_id = ?", uid).Order("sort_order asc, id asc").Preload("Groups", func(q *gorm.DB) *gorm.DB { return q.Where("user_id = ?", uid).Order("sort_order asc, id asc") }).Preload("Groups.Cards", func(q *gorm.DB) *gorm.DB { return q.Where("user_id = ?", uid).Order("sort_order asc, id asc") }).Preload("Groups.Cards.Addresses", func(q *gorm.DB) *gorm.DB { return q.Where("user_id = ?", uid).Order("sort_order asc, id asc") }).First(&d).Error
	if err == gorm.ErrRecordNotFound {
		d = database.Dashboard{UserID: uid, Name: "我的工作台"}
		if err = h.DB.Create(&d).Error; err != nil {
			c.JSON(500, gin.H{"error": "dashboard_create_failed"})
			return
		}
		g := database.DashboardGroup{DashboardID: d.ID, UserID: uid, Title: "常用网站"}
		if err = h.DB.Create(&g).Error; err != nil {
			c.JSON(500, gin.H{"error": "group_create_failed"})
			return
		}
		d.Groups = []database.DashboardGroup{g}
	} else if err != nil {
		c.JSON(500, gin.H{"error": "dashboard_load_failed"})
		return
	}
	for gi := range d.Groups {
		for ci := range d.Groups[gi].Cards {
			card := &d.Groups[gi].Cards[ci]
			card.Addresses = legacyCardAddresses(card)
		}
	}
	d.MonitorWidgets = parseMonitorWidgets(d.MonitorLayout)
	c.JSON(200, gin.H{"data": d})
}
func (h *DashboardHandler) CreateGroup(c *gin.Context) {
	var in groupInput
	if c.ShouldBindJSON(&in) != nil {
		c.JSON(400, gin.H{"error": "invalid_request"})
		return
	}
	uid := c.GetUint("user_id")
	var d database.Dashboard
	if h.DB.Where("user_id = ?", uid).First(&d).Error != nil {
		c.JSON(404, gin.H{"error": "dashboard_not_found"})
		return
	}
	var n int64
	if e := h.DB.Model(&database.DashboardGroup{}).Where("dashboard_id = ? AND user_id = ?", d.ID, uid).Count(&n).Error; e != nil {
		c.JSON(500, gin.H{"error": "group_create_failed"})
		return
	}
	g := database.DashboardGroup{DashboardID: d.ID, UserID: uid, Title: strings.TrimSpace(in.Title), SortOrder: int(n)}
	if e := h.DB.Create(&g).Error; e != nil {
		c.JSON(500, gin.H{"error": "group_create_failed"})
		return
	}
	c.JSON(201, gin.H{"data": g})
}
func (h *DashboardHandler) UpdateGroup(c *gin.Context) {
	var in groupInput
	if c.ShouldBindJSON(&in) != nil {
		c.JSON(400, gin.H{"error": "invalid_request"})
		return
	}
	var g database.DashboardGroup
	if e := h.DB.Where("id = ? AND user_id = ?", c.Param("id"), c.GetUint("user_id")).First(&g).Error; e != nil {
		if errors.Is(e, gorm.ErrRecordNotFound) {
			c.JSON(404, gin.H{"error": "group_not_found"})
			return
		}
		c.JSON(500, gin.H{"error": "group_update_failed"})
		return
	}
	// Update through the loaded row instead of relying on RowsAffected, which MySQL
	// reports as 0 when the submitted values equal the stored ones.
	if e := h.DB.Model(&g).Update("title", strings.TrimSpace(in.Title)).Error; e != nil {
		c.JSON(500, gin.H{"error": "group_update_failed"})
		return
	}
	c.Status(204)
}
func (h *DashboardHandler) DeleteGroup(c *gin.Context) {
	var luckyRuleIDs []string
	e := h.DB.Transaction(func(tx *gorm.DB) error {
		var g database.DashboardGroup
		if e := tx.Where("id = ? AND user_id = ?", c.Param("id"), c.GetUint("user_id")).First(&g).Error; e != nil {
			return e
		}
		var cardIDs []uint
		if e := tx.Model(&database.DashboardCard{}).Where("group_id = ? AND user_id = ?", g.ID, g.UserID).Pluck("id", &cardIDs).Error; e != nil {
			return e
		}
		if len(cardIDs) > 0 {
			if e := tx.Model(&database.DashboardCard{}).Where("id IN ? AND user_id = ? AND lucky_rule_id <> ''", cardIDs, g.UserID).Pluck("lucky_rule_id", &luckyRuleIDs).Error; e != nil {
				return e
			}
			if e := tx.Where("card_id IN ? AND user_id = ?", cardIDs, g.UserID).Delete(&database.DashboardCardAddress{}).Error; e != nil {
				return e
			}
		}
		if e := tx.Where("group_id = ? AND user_id = ?", g.ID, g.UserID).Delete(&database.DashboardCard{}).Error; e != nil {
			return e
		}
		return tx.Delete(&g).Error
	})
	if errors.Is(e, gorm.ErrRecordNotFound) {
		c.JSON(404, gin.H{"error": "group_not_found"})
		return
	}
	if e != nil {
		c.JSON(500, gin.H{"error": "group_delete_failed"})
		return
	}
	for _, ruleID := range luckyRuleIDs {
		recordDeletedLuckyRule(h.DB, ruleID)
	}
	c.Status(204)
}
func validCardURL(kind, raw string) bool {
	if kind != "link" || raw == "" {
		return true
	}
	u, e := url.ParseRequestURI(raw)
	return e == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// validCardEndpoints checks every address a card may hold and requires at least
// one address for link cards, so a link never ends up without a target.
func validCardEndpoints(kind, primary, lan, wan string) bool {
	urls := []string{primary, lan, wan}
	provided := 0
	for _, raw := range urls {
		if !validCardURL(kind, raw) {
			return false
		}
		if strings.TrimSpace(raw) != "" {
			provided++
		}
	}
	return kind != "link" || provided > 0
}
func (h *DashboardHandler) CreateCard(c *gin.Context) {
	var in cardInput
	if c.ShouldBindJSON(&in) != nil {
		c.JSON(400, gin.H{"error": "invalid_request"})
		return
	}
	kind := in.Kind
	if kind == "" {
		kind = "link"
	}
	uid := c.GetUint("user_id")
	microAppID := uint(0)
	if kind == "micro_app" {
		pkg, code := h.microAppWidget(uid, in.MicroAppID)
		if code != "" {
			c.JSON(400, gin.H{"error": code})
			return
		}
		microAppID = pkg.ID
		if in.Size == "" {
			in.Size = pkg.Size
		}
	}
	addresses, primary, lan, wan, ok := resolveCardAddresses(kind, in)
	if !ok {
		c.JSON(400, gin.H{"error": "invalid_url"})
		return
	}
	var g database.DashboardGroup
	if h.DB.Where("id = ? AND user_id = ?", c.Param("id"), uid).First(&g).Error != nil {
		c.JSON(404, gin.H{"error": "group_not_found"})
		return
	}
	var n int64
	if e := h.DB.Model(&database.DashboardCard{}).Where("group_id = ? AND user_id = ?", g.ID, uid).Count(&n).Error; e != nil {
		c.JSON(500, gin.H{"error": "card_create_failed"})
		return
	}
	size := in.Size
	if size == "" {
		size = "1x1"
	}
	card := database.DashboardCard{
		GroupID: g.ID, UserID: uid, Title: strings.TrimSpace(in.Title),
		URL: primary, URLLan: lan, URLWan: wan, Description: strings.TrimSpace(in.Description),
		Note: strings.TrimSpace(in.Note), Icon: in.Icon, Kind: kind, Size: size, MicroAppID: microAppID,
		SortOrder: int(n), IsPublic: in.IsPublic,
	}
	if e := h.DB.Transaction(func(tx *gorm.DB) error {
		if e := tx.Create(&card).Error; e != nil {
			return e
		}
		for i := range addresses {
			addresses[i].CardID = card.ID
			addresses[i].UserID = uid
		}
		if len(addresses) > 0 {
			if e := tx.Create(&addresses).Error; e != nil {
				return e
			}
		}
		return nil
	}); e != nil {
		c.JSON(500, gin.H{"error": "card_create_failed"})
		return
	}
	card.Addresses = addresses
	c.JSON(201, gin.H{"data": card})
}
func (h *DashboardHandler) UpdateCard(c *gin.Context) {
	var in cardInput
	if c.ShouldBindJSON(&in) != nil {
		c.JSON(400, gin.H{"error": "invalid_request"})
		return
	}
	if in.Kind == "" {
		in.Kind = "link"
	}
	microAppID := uint(0)
	if in.Kind == "micro_app" {
		pkg, code := h.microAppWidget(c.GetUint("user_id"), in.MicroAppID)
		if code != "" {
			c.JSON(400, gin.H{"error": code})
			return
		}
		microAppID = pkg.ID
	}
	addresses, primary, lan, wan, ok := resolveCardAddresses(in.Kind, in)
	if !ok {
		c.JSON(400, gin.H{"error": "invalid_url"})
		return
	}
	u := map[string]any{
		"title": strings.TrimSpace(in.Title), "url": primary,
		"url_lan": lan, "url_wan": wan,
		"description": strings.TrimSpace(in.Description), "note": strings.TrimSpace(in.Note),
		"icon": in.Icon, "is_public": in.IsPublic, "micro_app_id": microAppID,
	}
	if in.Kind != "" {
		u["kind"] = in.Kind
	}
	if in.Size != "" {
		u["size"] = in.Size
	}
	var card database.DashboardCard
	if e := h.DB.Where("id = ? AND user_id = ?", c.Param("cardId"), c.GetUint("user_id")).First(&card).Error; e != nil {
		if errors.Is(e, gorm.ErrRecordNotFound) {
			c.JSON(404, gin.H{"error": "card_not_found"})
			return
		}
		c.JSON(500, gin.H{"error": "card_update_failed"})
		return
	}
	if e := h.DB.Transaction(func(tx *gorm.DB) error {
		if e := tx.Model(&card).Updates(u).Error; e != nil {
			return e
		}
		if e := tx.Where("card_id = ? AND user_id = ?", card.ID, card.UserID).Delete(&database.DashboardCardAddress{}).Error; e != nil {
			return e
		}
		for i := range addresses {
			addresses[i].CardID = card.ID
			addresses[i].UserID = card.UserID
		}
		if len(addresses) > 0 {
			return tx.Create(&addresses).Error
		}
		return nil
	}); e != nil {
		c.JSON(500, gin.H{"error": "card_update_failed"})
		return
	}
	c.Status(204)
}
func (h *DashboardHandler) DeleteCard(c *gin.Context) {
	uid := c.GetUint("user_id")
	var luckyRuleID string
	err := h.DB.Transaction(func(tx *gorm.DB) error {
		var card database.DashboardCard
		if e := tx.Where("id = ? AND user_id = ?", c.Param("cardId"), uid).First(&card).Error; e != nil {
			return e
		}
		luckyRuleID = card.LuckyRuleID
		// 先删地址再删卡片：dashboard_card_addresses.card_id 有外键指向 dashboard_cards.id
		if e := tx.Where("card_id = ? AND user_id = ?", card.ID, uid).Delete(&database.DashboardCardAddress{}).Error; e != nil {
			return e
		}
		return tx.Where("id = ? AND user_id = ?", card.ID, uid).Delete(&database.DashboardCard{}).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(404, gin.H{"error": "card_not_found"})
		return
	}
	if err != nil {
		c.JSON(500, gin.H{"error": "card_delete_failed"})
		return
	}
	if luckyRuleID != "" {
		recordDeletedLuckyRule(h.DB, luckyRuleID)
	}
	c.Status(204)
}

func (h *DashboardHandler) ReorderCards(c *gin.Context) {
	var in reorderInput
	if c.ShouldBindJSON(&in) != nil {
		c.JSON(400, gin.H{"error": "invalid_request"})
		return
	}
	uid := c.GetUint("user_id")
	groupID := c.Param("id")
	var group database.DashboardGroup
	if h.DB.Where("id = ? AND user_id = ?", groupID, uid).First(&group).Error != nil {
		c.JSON(404, gin.H{"error": "group_not_found"})
		return
	}
	var cards []database.DashboardCard
	if err := h.DB.Where("group_id = ? AND user_id = ?", group.ID, uid).Find(&cards).Error; err != nil {
		c.JSON(500, gin.H{"error": "cards_load_failed"})
		return
	}
	if len(cards) != len(in.OrderedIDs) {
		c.JSON(400, gin.H{"error": "order_must_include_all_cards"})
		return
	}
	allowed := make(map[uint]bool, len(cards))
	for _, card := range cards {
		allowed[card.ID] = true
	}
	seen := map[uint]bool{}
	for _, id := range in.OrderedIDs {
		if !allowed[id] || seen[id] {
			c.JSON(400, gin.H{"error": "invalid_card_order"})
			return
		}
		seen[id] = true
	}
	err := h.DB.Transaction(func(tx *gorm.DB) error {
		for i, id := range in.OrderedIDs {
			if err := tx.Model(&database.DashboardCard{}).Where("id = ? AND group_id = ? AND user_id = ?", id, group.ID, uid).Update("sort_order", i).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		c.JSON(500, gin.H{"error": "card_reorder_failed"})
		return
	}
	c.Status(204)
}
func (h *DashboardHandler) ReorderGroups(c *gin.Context) {
	var in reorderInput
	if c.ShouldBindJSON(&in) != nil {
		c.JSON(400, gin.H{"error": "invalid_request"})
		return
	}
	uid := c.GetUint("user_id")
	var d database.Dashboard
	if h.DB.Where("user_id = ?", uid).First(&d).Error != nil {
		c.JSON(404, gin.H{"error": "dashboard_not_found"})
		return
	}
	var groups []database.DashboardGroup
	if err := h.DB.Where("dashboard_id = ? AND user_id = ?", d.ID, uid).Find(&groups).Error; err != nil {
		c.JSON(500, gin.H{"error": "groups_load_failed"})
		return
	}
	if len(groups) != len(in.OrderedIDs) {
		c.JSON(400, gin.H{"error": "order_must_include_all_groups"})
		return
	}
	allowed := map[uint]bool{}
	for _, g := range groups {
		allowed[g.ID] = true
	}
	seen := map[uint]bool{}
	for _, id := range in.OrderedIDs {
		if !allowed[id] || seen[id] {
			c.JSON(400, gin.H{"error": "invalid_group_order"})
			return
		}
		seen[id] = true
	}
	err := h.DB.Transaction(func(tx *gorm.DB) error {
		for i, id := range in.OrderedIDs {
			if err := tx.Model(&database.DashboardGroup{}).Where("id = ? AND dashboard_id = ? AND user_id = ?", id, d.ID, uid).Update("sort_order", i).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		c.JSON(500, gin.H{"error": "group_reorder_failed"})
		return
	}
	c.Status(204)
}

// MoveCard moves a card to another group (or another position in the same
// group) and renumbers both groups so their order stays contiguous.
func (h *DashboardHandler) MoveCard(c *gin.Context) {
	var in moveCardInput
	if c.ShouldBindJSON(&in) != nil {
		c.JSON(400, gin.H{"error": "invalid_request"})
		return
	}
	uid := c.GetUint("user_id")
	var card database.DashboardCard
	if e := h.DB.Where("id = ? AND user_id = ?", c.Param("cardId"), uid).First(&card).Error; e != nil {
		if errors.Is(e, gorm.ErrRecordNotFound) {
			c.JSON(404, gin.H{"error": "card_not_found"})
			return
		}
		c.JSON(500, gin.H{"error": "card_move_failed"})
		return
	}
	var target database.DashboardGroup
	if e := h.DB.Where("id = ? AND user_id = ?", in.GroupID, uid).First(&target).Error; e != nil {
		if errors.Is(e, gorm.ErrRecordNotFound) {
			c.JSON(404, gin.H{"error": "group_not_found"})
			return
		}
		c.JSON(500, gin.H{"error": "card_move_failed"})
		return
	}
	err := h.DB.Transaction(func(tx *gorm.DB) error {
		// Renumber the source group without the moved card.
		var source []database.DashboardCard
		if e := tx.Where("group_id = ? AND user_id = ? AND id <> ?", card.GroupID, uid, card.ID).
			Order("sort_order asc, id asc").Find(&source).Error; e != nil {
			return e
		}
		for i, item := range source {
			if e := tx.Model(&database.DashboardCard{}).Where("id = ? AND user_id = ?", item.ID, uid).
				Update("sort_order", i).Error; e != nil {
				return e
			}
		}
		// Rebuild the target group with the moved card inserted at position.
		var targetCards []database.DashboardCard
		if e := tx.Where("group_id = ? AND user_id = ? AND id <> ?", target.ID, uid, card.ID).
			Order("sort_order asc, id asc").Find(&targetCards).Error; e != nil {
			return e
		}
		position := in.Position
		if position < 0 {
			position = 0
		}
		if position > len(targetCards) {
			position = len(targetCards)
		}
		ordered := make([]uint, 0, len(targetCards)+1)
		for i, item := range targetCards {
			if i == position {
				ordered = append(ordered, card.ID)
			}
			ordered = append(ordered, item.ID)
		}
		if position >= len(targetCards) {
			ordered = append(ordered, card.ID)
		}
		for i, id := range ordered {
			if e := tx.Model(&database.DashboardCard{}).Where("id = ? AND user_id = ?", id, uid).
				Updates(map[string]any{"sort_order": i, "group_id": target.ID}).Error; e != nil {
				return e
			}
		}
		return nil
	})
	if err != nil {
		c.JSON(500, gin.H{"error": "card_move_failed"})
		return
	}
	c.Status(204)
}
