package httpapi

import (
	"errors"
	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"net/url"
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
type cardInput struct {
	Title       string `json:"title" binding:"required,min=1,max=120"`
	URL         string `json:"url" binding:"omitempty,max=2048"`
	URLLan      string `json:"url_lan" binding:"omitempty,max=2048"`
	URLWan      string `json:"url_wan" binding:"omitempty,max=2048"`
	Description string `json:"description" binding:"omitempty,max=500"`
	Note        string `json:"note" binding:"omitempty,max=500"`
	Icon        string `json:"icon" binding:"omitempty,max=32"`
	Kind        string `json:"kind" binding:"omitempty,oneof=link note"`
	Size        string `json:"size" binding:"omitempty,oneof=1x1 2x1 1x2 2x2 2x4 full"`
	IsPublic    bool   `json:"is_public"`
}

func (h *DashboardHandler) Get(c *gin.Context) {
	uid := c.GetUint("user_id")
	var d database.Dashboard
	err := h.DB.Where("user_id = ?", uid).Order("sort_order asc, id asc").Preload("Groups", func(q *gorm.DB) *gorm.DB { return q.Where("user_id = ?", uid).Order("sort_order asc, id asc") }).Preload("Groups.Cards", func(q *gorm.DB) *gorm.DB { return q.Where("user_id = ?", uid).Order("sort_order asc, id asc") }).First(&d).Error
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
	e := h.DB.Transaction(func(tx *gorm.DB) error {
		var g database.DashboardGroup
		if e := tx.Where("id = ? AND user_id = ?", c.Param("id"), c.GetUint("user_id")).First(&g).Error; e != nil {
			return e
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
	if !validCardEndpoints(kind, in.URL, in.URLLan, in.URLWan) {
		c.JSON(400, gin.H{"error": "invalid_url"})
		return
	}
	uid := c.GetUint("user_id")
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
		URL: strings.TrimSpace(in.URL), URLLan: strings.TrimSpace(in.URLLan),
		URLWan: strings.TrimSpace(in.URLWan), Description: strings.TrimSpace(in.Description),
		Note: strings.TrimSpace(in.Note), Icon: in.Icon, Kind: kind, Size: size,
		SortOrder: int(n), IsPublic: in.IsPublic,
	}
	if e := h.DB.Create(&card).Error; e != nil {
		c.JSON(500, gin.H{"error": "card_create_failed"})
		return
	}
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
	if !validCardEndpoints(in.Kind, in.URL, in.URLLan, in.URLWan) {
		c.JSON(400, gin.H{"error": "invalid_url"})
		return
	}
	u := map[string]any{
		"title": strings.TrimSpace(in.Title), "url": strings.TrimSpace(in.URL),
		"url_lan": strings.TrimSpace(in.URLLan), "url_wan": strings.TrimSpace(in.URLWan),
		"description": strings.TrimSpace(in.Description), "note": strings.TrimSpace(in.Note),
		"icon": in.Icon, "is_public": in.IsPublic,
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
	if e := h.DB.Model(&card).Updates(u).Error; e != nil {
		c.JSON(500, gin.H{"error": "card_update_failed"})
		return
	}
	c.Status(204)
}
func (h *DashboardHandler) DeleteCard(c *gin.Context) {
	r := h.DB.Where("id = ? AND user_id = ?", c.Param("cardId"), c.GetUint("user_id")).Delete(&database.DashboardCard{})
	if r.Error != nil {
		c.JSON(500, gin.H{"error": "card_delete_failed"})
		return
	}
	if r.RowsAffected == 0 {
		c.JSON(404, gin.H{"error": "card_not_found"})
		return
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
