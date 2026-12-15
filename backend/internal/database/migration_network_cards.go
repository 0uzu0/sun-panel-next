package database

import (
	"strings"
	"time"

	"gorm.io/gorm"
)

// DashboardCardAddress is one address a link card can hold. Scope is a free-form
// network tag ("default", "lan", "wan", or a user-defined one) matched by the
// owner's network rules; the legacy url/url_lan/url_wan columns on the card are
// kept in sync with the first address of each well-known scope so older clients
// and share links keep working.
type DashboardCardAddress struct {
	ID        uint      `json:"id" gorm:"primaryKey"`
	CardID    uint      `json:"card_id" gorm:"not null;index"`
	UserID    uint      `json:"user_id" gorm:"not null;index"`
	Label     string    `json:"label" gorm:"size:100"`
	Scope     string    `json:"scope" gorm:"size:32;not null;default:default"`
	URL       string    `json:"url" gorm:"size:2048;not null"`
	SortOrder int       `json:"sort_order" gorm:"not null;default:0"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// NetworkRule maps the hostname the visitor sees to the address scope a card
// should open. Patterns are matched in order and may use a leading or trailing
// wildcard ("*.example.com", "nas.*").
type NetworkRule struct {
	ID          uint      `json:"id" gorm:"primaryKey"`
	UserID      uint      `json:"user_id" gorm:"not null;index"`
	Pattern     string    `json:"pattern" gorm:"size=255;not null"`
	TargetScope string    `json:"target_scope" gorm:"size=32;not null;default:default"`
	Enabled     bool      `json:"enabled" gorm:"not null;default:true"`
	SortOrder   int       `json:"sort_order" gorm:"not null;default:0"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func migrateNetworkCards(db *gorm.DB) error {
	if err := db.AutoMigrate(&DashboardCardAddress{}, &NetworkRule{}); err != nil {
		return err
	}
	var cards []DashboardCard
	if err := db.Find(&cards).Error; err != nil {
		return err
	}
	for _, card := range cards {
		// Idempotent: never duplicate rows that already exist for this card.
		var count int64
		if err := db.Model(&DashboardCardAddress{}).Where("card_id = ?", card.ID).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			continue
		}
		rows := make([]DashboardCardAddress, 0, 3)
		add := func(scope, label, raw string) {
			raw = strings.TrimSpace(raw)
			if raw == "" {
				return
			}
			rows = append(rows, DashboardCardAddress{
				CardID: card.ID, UserID: card.UserID, Label: label,
				Scope: scope, URL: raw, SortOrder: len(rows),
			})
		}
		add("default", "默认", card.URL)
		add("lan", "内网", card.URLLan)
		add("wan", "外网", card.URLWan)
		if len(rows) == 0 {
			continue
		}
		if err := db.Create(&rows).Error; err != nil {
			return err
		}
	}
	return nil
}
