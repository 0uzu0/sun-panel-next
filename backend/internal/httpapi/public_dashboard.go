package httpapi

import (
	"net/http"
	"strings"

	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type PublicDashboardHandler struct{ DB *gorm.DB }

func (h *PublicDashboardHandler) Get(c *gin.Context) {
	var setting database.SystemSetting
	if err := h.DB.Where("`key`=?", "public_access_enabled").First(&setting).Error; err != nil || !strings.EqualFold(setting.Value, "true") {
		c.JSON(http.StatusNotFound, gin.H{"error": "public_access_disabled"})
		return
	}
	var groupIDs []uint
	if err := h.DB.Model(&database.DashboardCard{}).Where("is_public = ?", true).Distinct("group_id").Pluck("group_id", &groupIDs).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "public_dashboard_load_failed"})
		return
	}
	if len(groupIDs) == 0 {
		c.JSON(http.StatusOK, gin.H{"data": gin.H{"groups": []any{}}})
		return
	}
	var groups []database.DashboardGroup
	if err := h.DB.Where("id IN ?", groupIDs).Order("sort_order asc, id asc").Find(&groups).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "public_dashboard_load_failed"})
		return
	}
	out := make([]gin.H, 0, len(groups))
	for _, group := range groups {
		var cards []database.DashboardCard
		if err := h.DB.Where("group_id=? AND is_public=?", group.ID, true).Order("sort_order asc,id asc").Find(&cards).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "public_dashboard_load_failed"})
			return
		}
		safe := make([]gin.H, 0, len(cards))
		for _, card := range cards {
			// A card whose Lucky rule disappeared points at a dead address;
			// keep it out of the public dashboard until the rule returns.
			if card.LuckyMissing {
				continue
			}
			// Visitors outside the owner's network must only ever receive the
			// public address, and the private note stays behind the login.
			// Text cards (kind=note) carry no URL: publish only their
			// description, never the private note field.
			publicURL := card.URLWan
			if publicURL == "" {
				publicURL = card.URL
			}
			if publicURL == "" && card.Kind != "note" {
				continue
			}
			safe = append(safe, gin.H{
				"title": card.Title, "url": publicURL, "description": card.Description,
				"icon": card.Icon, "size": card.Size, "kind": card.Kind,
			})
		}
		if len(safe) > 0 {
			out = append(out, gin.H{"title": group.Title, "cards": safe})
		}
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"groups": out}})
}
