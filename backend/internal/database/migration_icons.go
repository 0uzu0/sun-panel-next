package database

import (
	"time"

	"gorm.io/gorm"
)

// IconAsset is the metadata row for one uploaded dashboard icon. The bytes live
// on disk as <IconStorageDir>/<Hash>.<Ext>. Because Hash is the sha256 of the
// content and carries a unique index, identical images are stored and served
// exactly once no matter how many users upload them.
type IconAsset struct {
	ID        uint      `gorm:"primaryKey"`
	Hash      string    `gorm:"size:64;uniqueIndex;not null"`
	Ext       string    `gorm:"size:8;not null"`
	Name      string    `gorm:"size:120;not null"`
	Size      int64     `gorm:"not null"`
	MimeType  string    `gorm:"size:64;not null"`
	CreatedBy uint      `gorm:"index;not null"`
	CreatedAt time.Time `gorm:"not null"`
}

func migrateIcons(db *gorm.DB) error { return db.AutoMigrate(&IconAsset{}) }

// MigrateIcons exposes the icon schema to callers outside this package (the
// httpapi tests) while Migrate keeps applying the unexported step.
func MigrateIcons(db *gorm.DB) error { return migrateIcons(db) }
