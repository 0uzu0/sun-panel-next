package database

import (
	"time"

	"gorm.io/gorm"
)

type QuickNote struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	UserID    uint      `gorm:"not null;index:idx_quick_notes_user_updated" json:"user_id"`
	Title     string    `gorm:"size:120;not null" json:"title"`
	Content   string    `gorm:"type:text;not null" json:"content"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `gorm:"index:idx_quick_notes_user_updated" json:"updated_at"`
}

func migrateQuickNotes(db *gorm.DB) error {
	return db.AutoMigrate(&QuickNote{})
}
