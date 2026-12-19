package database

import (
	"gorm.io/gorm"
	"time"
)

type Dashboard struct {
	ID        uint   `json:"id" gorm:"primaryKey"`
	UserID    uint   `json:"user_id" gorm:"not null;uniqueIndex:idx_dashboard_user_name"`
	Name      string `json:"name" gorm:"size:100;not null;uniqueIndex:idx_dashboard_user_name"`
	SortOrder int    `json:"sort_order" gorm:"not null;default:0"`
	// MonitorLayout stores the per-dashboard order and size of system monitor
	// widgets as JSON. It is a user-owned layout preference, so it deliberately
	// lives with the dashboard rather than in the global appearance settings.
	MonitorLayout  string           `json:"-" gorm:"type:text"`
	MonitorWidgets []MonitorWidget  `json:"monitor_widgets,omitempty" gorm:"-"`
	CreatedAt      time.Time        `json:"created_at"`
	UpdatedAt      time.Time        `json:"updated_at"`
	Groups         []DashboardGroup `json:"groups" gorm:"foreignKey:DashboardID"`
}

// MonitorWidget is one persisted system monitor layout entry. Only the known
// widget ids (cpu, memory, disk) and the same size presets as cards are valid.
type MonitorWidget struct {
	ID   string `json:"id"`
	Size string `json:"size"`
}
type DashboardGroup struct {
	ID          uint            `json:"id" gorm:"primaryKey"`
	DashboardID uint            `json:"dashboard_id" gorm:"not null;index"`
	UserID      uint            `json:"user_id" gorm:"not null;index"`
	Title       string          `json:"title" gorm:"size:100;not null"`
	SortOrder   int             `json:"sort_order" gorm:"not null;default:0"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
	Cards       []DashboardCard `json:"cards" gorm:"foreignKey:GroupID"`
}
type DashboardCard struct {
	ID      uint   `json:"id" gorm:"primaryKey"`
	GroupID uint   `json:"group_id" gorm:"not null;index"`
	UserID  uint   `json:"user_id" gorm:"not null;index"`
	Title   string `json:"title" gorm:"size:120;not null"`
	URL     string `json:"url" gorm:"size:2048"`
	// URLLan and URLWan let one card hold a private-network address and a
	// public one; the frontend picks whichever matches the visitor's network.
	URLLan      string `json:"url_lan" gorm:"size:2048"`
	URLWan      string `json:"url_wan" gorm:"size:2048"`
	Description string `json:"description" gorm:"size:500"`
	// Note is shown only to signed-in users and is never part of a public
	// dashboard response.
	Note string `json:"note" gorm:"size:500"`
	Icon string `json:"icon" gorm:"size:512"`
	Kind string `json:"kind" gorm:"size:24;not null;default:link"`
	Size string `json:"size" gorm:"size:8;not null;default:1x1"`
	// MicroAppID points at micro_app_packages.id when Kind is "micro_app";
	// zero means the card is a link or a note.
	MicroAppID uint `json:"micro_app_id" gorm:"not null;default:0;index"`
	SortOrder  int  `json:"sort_order" gorm:"not null;default:0"`
	IsPublic   bool `json:"is_public" gorm:"not null;default:false;index"`
	// LuckyRuleID links a card to the Lucky reverse-proxy rule that created it;
	// LuckyMissing flags a card whose rule disappeared from Lucky. Synced cards
	// are matched by rule id across syncs, so manual cards never collide.
	LuckyRuleID   string     `json:"lucky_rule_id" gorm:"size:255;index"`
	LuckyMissing  bool       `json:"lucky_missing" gorm:"not null;default:false"`
	LuckySyncedAt *time.Time `json:"lucky_synced_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
	// Addresses holds every configured address of a link card; the three URL
	// columns above mirror the first address of scope default/lan/wan.
	Addresses []DashboardCardAddress `json:"addresses,omitempty" gorm:"foreignKey:CardID"`
}

func migrateDashboard(db *gorm.DB) error {
	return db.AutoMigrate(&Dashboard{}, &DashboardGroup{}, &DashboardCard{})
}
