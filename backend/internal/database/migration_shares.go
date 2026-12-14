package database

import (
	"time"

	"gorm.io/gorm"
)

// ShareLink is a public, read-only grant on one dashboard group or one card.
// Token is the unguessable path segment of the public URL and is the only
// credential a visitor needs; PasswordHash is an optional second factor and is
// stored exactly like a user password hash. An empty PasswordHash means the
// link is open to anyone who knows the token, and a nil ExpiresAt means the
// link never expires.
type ShareLink struct {
	ID           uint       `gorm:"primaryKey"`
	Token        string     `gorm:"size:64;uniqueIndex;not null"`
	Scope        string     `gorm:"size:8;not null"`   // "group" | "card"
	TargetID     uint       `gorm:"index;not null"`    // DashboardGroup.ID or DashboardCard.ID
	PasswordHash string     `gorm:"size:256;not null"` // empty = no password
	ExpiresAt    *time.Time `gorm:"index"`
	CreatedBy    uint       `gorm:"index;not null"`
	CreatedAt    time.Time  `gorm:"not null"`
}

func migrateShares(db *gorm.DB) error { return db.AutoMigrate(&ShareLink{}) }
