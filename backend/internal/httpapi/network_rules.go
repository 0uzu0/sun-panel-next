package httpapi

import (
	"strings"

	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const maxNetworkRules = 50

// NetworkRulesHandler manages the per-user hostname patterns that select which
// address scope a card opens. Rules are stored in evaluation order and replaced
// as a whole by the settings dialog.
type NetworkRulesHandler struct{ DB *gorm.DB }

type networkRuleInput struct {
	Pattern     string `json:"pattern"`
	TargetScope string `json:"target_scope"`
	Enabled     *bool  `json:"enabled"`
}

type networkRulesInput struct {
	Rules []networkRuleInput `json:"rules"`
}

// normalizeNetworkPattern lowercases a hostname pattern and rejects values that
// are too long or contain anything other than host/path-free wildcard syntax.
func normalizeNetworkPattern(raw string) (string, bool) {
	pattern := strings.ToLower(strings.TrimSpace(raw))
	if pattern == "" || len(pattern) > 255 || strings.ContainsAny(pattern, " \t\r\n/\\") {
		return "", false
	}
	for _, r := range pattern {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
		case r == '.', r == '-', r == '_', r == '*', r == ':', r == '[', r == ']':
		default:
			return "", false
		}
	}
	return pattern, true
}

func (h *NetworkRulesHandler) List(c *gin.Context) {
	rules := make([]database.NetworkRule, 0)
	if err := h.DB.Where("user_id = ?", c.GetUint("user_id")).Order("sort_order asc, id asc").Find(&rules).Error; err != nil {
		c.JSON(500, gin.H{"error": "network_rules_load_failed"})
		return
	}
	c.JSON(200, gin.H{"data": rules})
}

func (h *NetworkRulesHandler) Replace(c *gin.Context) {
	var in networkRulesInput
	if c.ShouldBindJSON(&in) != nil {
		c.JSON(400, gin.H{"error": "invalid_request"})
		return
	}
	if len(in.Rules) > maxNetworkRules {
		c.JSON(400, gin.H{"error": "invalid_request"})
		return
	}
	uid := c.GetUint("user_id")
	rules := make([]database.NetworkRule, 0, len(in.Rules))
	for i, item := range in.Rules {
		pattern, ok := normalizeNetworkPattern(item.Pattern)
		if !ok {
			c.JSON(400, gin.H{"error": "invalid_request"})
			return
		}
		scope := normalizeCardScope(item.TargetScope)
		if !cardScopePattern.MatchString(scope) {
			c.JSON(400, gin.H{"error": "invalid_request"})
			return
		}
		enabled := true
		if item.Enabled != nil {
			enabled = *item.Enabled
		}
		rules = append(rules, database.NetworkRule{
			UserID: uid, Pattern: pattern, TargetScope: scope,
			Enabled: enabled, SortOrder: i,
		})
	}
	err := h.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", uid).Delete(&database.NetworkRule{}).Error; err != nil {
			return err
		}
		if len(rules) == 0 {
			return nil
		}
		return tx.Create(&rules).Error
	})
	if err != nil {
		c.JSON(500, gin.H{"error": "network_rules_save_failed"})
		return
	}
	c.JSON(200, gin.H{"data": rules})
}
