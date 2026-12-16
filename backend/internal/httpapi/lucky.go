package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"github.com/0uzu0/sun-panel-next/backend/internal/lucky"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const (
	luckyConfigSettingKey    = "lucky_config"
	defaultLuckySyncInterval = 60
	minLuckySyncInterval     = 15
	maxLuckySyncInterval     = 1440
)

var (
	errLuckyDisabled         = errors.New("lucky sync disabled")
	errLuckyConfigIncomplete = errors.New("lucky config incomplete")
	errLuckyConfigChanged    = errors.New("lucky config changed during sync")
	errLuckyAPIFailed        = errors.New("lucky api failed")
)

// luckySyncMu serialises manual and scheduled syncs so two runs never create
// the same card twice.
var luckySyncMu sync.Mutex

// luckyConfig is persisted as one JSON value in system_settings so the Lucky
// connection and sync bookkeeping stay admin-owned and do not add columns to
// the dashboard tables.
type luckyConfig struct {
	Enabled                 bool       `json:"enabled"`
	AutoSync                bool       `json:"auto_sync"`
	AutoSyncIntervalMinutes int        `json:"auto_sync_interval_minutes"`
	BaseURL                 string     `json:"base_url"`
	OpenToken               string     `json:"open_token"`
	DefaultGroupID          uint       `json:"default_group_id"`
	OwnerUserID             uint       `json:"owner_user_id,omitempty"`
	DeletedRuleIDs          []string   `json:"deleted_rule_ids"`
	LastSyncAt              *time.Time `json:"last_sync_at"`
}

type luckyConfigInput struct {
	Enabled                 *bool   `json:"enabled"`
	AutoSync                *bool   `json:"auto_sync"`
	AutoSyncIntervalMinutes *int    `json:"auto_sync_interval_minutes"`
	BaseURL                 *string `json:"base_url"`
	OpenToken               *string `json:"open_token"`
	DefaultGroupID          *uint   `json:"default_group_id"`
}

type luckySyncResult struct {
	Created       int      `json:"created"`
	Updated       int      `json:"updated"`
	MarkedMissing int      `json:"marked_missing"`
	Skipped       int      `json:"skipped"`
	Errors        []string `json:"errors"`
}

type luckyMissingCard struct {
	ID     uint   `json:"id"`
	Title  string `json:"title"`
	RuleID string `json:"rule_id"`
}

type LuckyHandler struct{ DB *gorm.DB }

func defaultLuckyConfig() luckyConfig {
	return luckyConfig{
		AutoSyncIntervalMinutes: defaultLuckySyncInterval,
		DeletedRuleIDs:          []string{},
	}
}

func loadLuckyConfig(db *gorm.DB) (luckyConfig, error) {
	cfg := defaultLuckyConfig()
	var setting database.SystemSetting
	err := db.Where("`key` = ?", luckyConfigSettingKey).First(&setting).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	if strings.TrimSpace(setting.Value) == "" {
		return cfg, nil
	}
	if err := json.Unmarshal([]byte(setting.Value), &cfg); err != nil {
		return defaultLuckyConfig(), nil
	}
	if cfg.AutoSyncIntervalMinutes < minLuckySyncInterval {
		cfg.AutoSyncIntervalMinutes = defaultLuckySyncInterval
	}
	if cfg.AutoSyncIntervalMinutes > maxLuckySyncInterval {
		cfg.AutoSyncIntervalMinutes = maxLuckySyncInterval
	}
	if cfg.DeletedRuleIDs == nil {
		cfg.DeletedRuleIDs = []string{}
	}
	return cfg, nil
}

func saveLuckyConfig(db *gorm.DB, cfg luckyConfig) error {
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	var setting database.SystemSetting
	err = db.Where("`key` = ?", luckyConfigSettingKey).First(&setting).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return db.Create(&database.SystemSetting{Key: luckyConfigSettingKey, Value: string(raw)}).Error
	}
	if err != nil {
		return err
	}
	return db.Model(&setting).Updates(map[string]any{"value": string(raw), "updated_at": time.Now().UTC()}).Error
}

// recordDeletedLuckyRule remembers a Lucky rule whose card the user deleted so
// the next sync does not recreate it. Restoring skipped rules clears the list.
func recordDeletedLuckyRule(db *gorm.DB, ruleID string) {
	ruleID = strings.TrimSpace(ruleID)
	if ruleID == "" {
		return
	}
	cfg, err := loadLuckyConfig(db)
	if err != nil {
		return
	}
	for _, id := range cfg.DeletedRuleIDs {
		if id == ruleID {
			return
		}
	}
	cfg.DeletedRuleIDs = append(cfg.DeletedRuleIDs, ruleID)
	_ = saveLuckyConfig(db, cfg)
}

func (h *LuckyHandler) Config(c *gin.Context) {
	cfg, err := loadLuckyConfig(h.DB)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "lucky_config_load_failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": cfg})
}

func (h *LuckyHandler) UpdateConfig(c *gin.Context) {
	var in luckyConfigInput
	if c.ShouldBindJSON(&in) != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
		return
	}
	cfg, err := loadLuckyConfig(h.DB)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "lucky_config_load_failed"})
		return
	}
	if in.Enabled != nil {
		cfg.Enabled = *in.Enabled
	}
	if in.AutoSync != nil {
		cfg.AutoSync = *in.AutoSync
	}
	if in.AutoSyncIntervalMinutes != nil {
		cfg.AutoSyncIntervalMinutes = *in.AutoSyncIntervalMinutes
	}
	if in.BaseURL != nil {
		cfg.BaseURL = strings.TrimRight(strings.TrimSpace(*in.BaseURL), "/")
	}
	if in.OpenToken != nil {
		cfg.OpenToken = strings.TrimSpace(*in.OpenToken)
	}
	if in.DefaultGroupID != nil {
		cfg.DefaultGroupID = *in.DefaultGroupID
	}
	if cfg.AutoSyncIntervalMinutes < minLuckySyncInterval {
		cfg.AutoSyncIntervalMinutes = defaultLuckySyncInterval
	}
	if cfg.AutoSyncIntervalMinutes > maxLuckySyncInterval {
		cfg.AutoSyncIntervalMinutes = maxLuckySyncInterval
	}
	if cfg.BaseURL != "" {
		lower := strings.ToLower(cfg.BaseURL)
		if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_lucky_base_url"})
			return
		}
	}
	if len(cfg.BaseURL) > 2048 || len(cfg.OpenToken) > 512 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
		return
	}
	uid := c.GetUint("user_id")
	if cfg.DefaultGroupID != 0 {
		var group database.DashboardGroup
		if h.DB.Where("id = ? AND user_id = ?", cfg.DefaultGroupID, uid).First(&group).Error != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "group_not_found"})
			return
		}
	}
	cfg.OwnerUserID = uid
	if err := saveLuckyConfig(h.DB, cfg); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "lucky_config_save_failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": cfg})
}

func (h *LuckyHandler) Sync(c *gin.Context) {
	var in struct {
		RestoreSkipped bool `json:"restore_skipped"`
	}
	_ = c.ShouldBindJSON(&in)
	result, err := runLuckySync(h.DB, c.GetUint("user_id"), in.RestoreSkipped, false)
	if err != nil {
		status, code := luckyErrorResponse(err)
		c.JSON(status, gin.H{"error": code})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": result})
}

func (h *LuckyHandler) MissingCards(c *gin.Context) {
	cards, err := missingLuckyCards(h.DB, c.GetUint("user_id"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "lucky_cards_load_failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": cards})
}

func (h *LuckyHandler) DeleteMissing(c *gin.Context) {
	var in struct {
		IDs []uint `json:"ids"`
	}
	if c.ShouldBindJSON(&in) != nil || len(in.IDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
		return
	}
	uid := c.GetUint("user_id")
	var cards []database.DashboardCard
	if err := h.DB.Where("user_id = ? AND lucky_missing = ? AND lucky_rule_id <> '' AND id IN ?", uid, true, in.IDs).Find(&cards).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "lucky_card_delete_failed"})
		return
	}
	if len(cards) == 0 {
		c.JSON(http.StatusOK, gin.H{"data": gin.H{"deleted": 0}})
		return
	}
	ids := make([]uint, 0, len(cards))
	for _, card := range cards {
		ids = append(ids, card.ID)
	}
	err := h.DB.Transaction(func(tx *gorm.DB) error {
		if e := tx.Where("card_id IN ? AND user_id = ?", ids, uid).Delete(&database.DashboardCardAddress{}).Error; e != nil {
			return e
		}
		return tx.Where("id IN ? AND user_id = ?", ids, uid).Delete(&database.DashboardCard{}).Error
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "lucky_card_delete_failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"deleted": len(ids)}})
}

func missingLuckyCards(db *gorm.DB, uid uint) ([]luckyMissingCard, error) {
	var cards []database.DashboardCard
	if err := db.Where("user_id = ? AND lucky_missing = ? AND lucky_rule_id <> ''", uid, true).
		Order("id asc").Find(&cards).Error; err != nil {
		return nil, err
	}
	out := make([]luckyMissingCard, 0, len(cards))
	for _, card := range cards {
		out = append(out, luckyMissingCard{ID: card.ID, Title: card.Title, RuleID: card.LuckyRuleID})
	}
	return out, nil
}

func luckyErrorResponse(err error) (int, string) {
	switch {
	case errors.Is(err, errLuckyDisabled):
		return http.StatusBadRequest, "lucky_disabled"
	case errors.Is(err, errLuckyConfigIncomplete):
		return http.StatusBadRequest, "lucky_config_incomplete"
	case errors.Is(err, errLuckyConfigChanged):
		return http.StatusConflict, "lucky_config_changed"
	case errors.Is(err, errLuckyAPIFailed):
		return http.StatusBadGateway, "lucky_api_failed"
	default:
		return http.StatusInternalServerError, "lucky_sync_failed"
	}
}

// runLuckySync fetches Lucky's rules and reconciles them with the caller's
// cards: new rules create cards, changed rules update the addresses, and rules
// that disappeared are flagged missing instead of being deleted.
func runLuckySync(db *gorm.DB, uid uint, restoreSkipped, automatic bool) (luckySyncResult, error) {
	result := luckySyncResult{Errors: []string{}}
	luckySyncMu.Lock()
	defer luckySyncMu.Unlock()

	cfg, err := loadLuckyConfig(db)
	if err != nil {
		return result, err
	}
	if !cfg.Enabled || (automatic && !cfg.AutoSync) {
		return result, errLuckyDisabled
	}
	if cfg.BaseURL == "" || cfg.OpenToken == "" {
		return result, errLuckyConfigIncomplete
	}
	if restoreSkipped {
		cfg.DeletedRuleIDs = []string{}
		if err := saveLuckyConfig(db, cfg); err != nil {
			return result, err
		}
	}
	rules, err := lucky.FetchRules(context.Background(), cfg.BaseURL, cfg.OpenToken)
	if err != nil {
		return result, fmt.Errorf("%w: %v", errLuckyAPIFailed, err)
	}
	// The config may have been edited while the HTTP call was in flight.
	latest, err := loadLuckyConfig(db)
	if err != nil {
		return result, err
	}
	if latest.BaseURL != cfg.BaseURL || latest.OpenToken != cfg.OpenToken || !latest.Enabled {
		return result, errLuckyConfigChanged
	}

	var cards []database.DashboardCard
	if err := db.Where("user_id = ? AND lucky_rule_id <> ''", uid).Find(&cards).Error; err != nil {
		return result, err
	}
	byRule := make(map[string]*database.DashboardCard, len(cards))
	for i := range cards {
		byRule[cards[i].LuckyRuleID] = &cards[i]
	}
	deleted := make(map[string]bool, len(cfg.DeletedRuleIDs))
	for _, id := range cfg.DeletedRuleIDs {
		deleted[id] = true
	}
	now := time.Now().UTC()
	seen := make(map[string]bool, len(rules))

	for _, rule := range rules {
		if rule.ServiceType != lucky.ServiceReverseProxy {
			continue
		}
		seen[rule.RuleID] = true
		if deleted[rule.RuleID] {
			result.Skipped++
			continue
		}
		external, err := lucky.BuildExternalURL(rule.FrontendDomain, cfg.BaseURL, rule.ListenPort, rule.EnableTLS)
		if err != nil {
			result.Errors = append(result.Errors, err.Error())
			continue
		}
		lan := lucky.BackendLocationURL(rule.BackendLocation)
		name := lucky.DeriveCardName(rule.FrontendDomain, rule.Name)
		legacyName := lucky.DeriveCardName(rule.FrontendDomain, "")
		existing := byRule[rule.RuleID]
		if existing == nil {
			if err := createLuckyCard(db, uid, cfg.DefaultGroupID, rule.RuleID, name, external, lan, now); err != nil {
				result.Errors = append(result.Errors, err.Error())
				continue
			}
			result.Created++
			continue
		}
		urlsChanged := existing.URL != external || existing.URLLan != lan || existing.URLWan != external
		renamed := existing.Title == legacyName && name != legacyName
		if !urlsChanged && !renamed && !existing.LuckyMissing {
			continue
		}
		updates := map[string]any{
			"url": external, "url_lan": lan, "url_wan": external,
			"lucky_missing": false, "lucky_synced_at": now,
		}
		if renamed {
			updates["title"] = name
		}
		err = db.Transaction(func(tx *gorm.DB) error {
			if e := tx.Model(&database.DashboardCard{}).Where("id = ? AND user_id = ?", existing.ID, uid).Updates(updates).Error; e != nil {
				return e
			}
			if !urlsChanged {
				return nil
			}
			if e := tx.Where("card_id = ? AND user_id = ?", existing.ID, uid).Delete(&database.DashboardCardAddress{}).Error; e != nil {
				return e
			}
			addresses := luckyCardAddresses(existing.ID, uid, external, lan)
			return tx.Create(&addresses).Error
		})
		if err != nil {
			result.Errors = append(result.Errors, err.Error())
			continue
		}
		result.Updated++
	}

	for ruleID, card := range byRule {
		if seen[ruleID] || deleted[ruleID] || card.LuckyMissing {
			continue
		}
		if err := db.Model(&database.DashboardCard{}).Where("id = ? AND user_id = ?", card.ID, uid).
			Updates(map[string]any{"lucky_missing": true, "lucky_synced_at": now}).Error; err != nil {
			result.Errors = append(result.Errors, err.Error())
			continue
		}
		result.MarkedMissing++
	}

	latest.LastSyncAt = &now
	if err := saveLuckyConfig(db, latest); err != nil {
		log.Printf("lucky sync: persist last_sync_at: %v", err)
	}
	return result, nil
}

// ensureLuckyGroup resolves the group new cards go into, creating the default
// dashboard/group when the user has none yet.
func ensureLuckyGroup(tx *gorm.DB, uid, defaultGroupID uint) (database.DashboardGroup, error) {
	if defaultGroupID != 0 {
		var group database.DashboardGroup
		if err := tx.Where("id = ? AND user_id = ?", defaultGroupID, uid).First(&group).Error; err == nil {
			return group, nil
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return group, err
		}
	}
	var dashboard database.Dashboard
	if err := tx.Where("user_id = ?", uid).Order("sort_order asc, id asc").First(&dashboard).Error; err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return database.DashboardGroup{}, err
		}
		dashboard = database.Dashboard{UserID: uid, Name: "我的工作台"}
		if err := tx.Create(&dashboard).Error; err != nil {
			return database.DashboardGroup{}, err
		}
	}
	var group database.DashboardGroup
	if err := tx.Where("dashboard_id = ? AND user_id = ?", dashboard.ID, uid).Order("sort_order asc, id asc").First(&group).Error; err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return database.DashboardGroup{}, err
		}
		group = database.DashboardGroup{DashboardID: dashboard.ID, UserID: uid, Title: "常用网站"}
		if err := tx.Create(&group).Error; err != nil {
			return database.DashboardGroup{}, err
		}
	}
	return group, nil
}

func luckyCardAddresses(cardID, uid uint, external, lan string) []database.DashboardCardAddress {
	out := make([]database.DashboardCardAddress, 0, 3)
	add := func(scope, raw string) {
		if raw == "" {
			return
		}
		out = append(out, database.DashboardCardAddress{
			CardID: cardID, UserID: uid, Label: defaultScopeLabel(scope),
			Scope: scope, URL: raw, SortOrder: len(out),
		})
	}
	add("default", external)
	add("lan", lan)
	add("wan", external)
	return out
}

func createLuckyCard(db *gorm.DB, uid, defaultGroupID uint, ruleID, name, external, lan string, now time.Time) error {
	return db.Transaction(func(tx *gorm.DB) error {
		group, err := ensureLuckyGroup(tx, uid, defaultGroupID)
		if err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&database.DashboardCard{}).Where("group_id = ? AND user_id = ?", group.ID, uid).Count(&count).Error; err != nil {
			return err
		}
		card := database.DashboardCard{
			GroupID: group.ID, UserID: uid, Title: name,
			URL: external, URLLan: lan, URLWan: external,
			Kind: "link", Size: "1x1", SortOrder: int(count),
			LuckyRuleID: ruleID, LuckyMissing: false, LuckySyncedAt: &now,
		}
		if err := tx.Create(&card).Error; err != nil {
			return err
		}
		addresses := luckyCardAddresses(card.ID, uid, external, lan)
		if len(addresses) > 0 {
			return tx.Create(&addresses).Error
		}
		return nil
	})
}

// StartLuckyAutoSync runs the scheduled sync when the admin enabled it. It is
// a no-op loop until a config exists, so it costs nothing in tests or when the
// feature is unused.
func StartLuckyAutoSync(db *gorm.DB) {
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		var lastAttempt time.Time
		for range ticker.C {
			cfg, err := loadLuckyConfig(db)
			if err != nil || !cfg.Enabled || !cfg.AutoSync || cfg.BaseURL == "" || cfg.OpenToken == "" || cfg.OwnerUserID == 0 {
				continue
			}
			interval := time.Duration(cfg.AutoSyncIntervalMinutes) * time.Minute
			now := time.Now()
			if cfg.LastSyncAt != nil && now.Sub(*cfg.LastSyncAt) < interval {
				continue
			}
			if now.Sub(lastAttempt) < interval {
				continue
			}
			lastAttempt = now
			if _, err := runLuckySync(db, cfg.OwnerUserID, false, true); err != nil {
				log.Printf("lucky auto sync failed: %v", err)
			}
		}
	}()
}
