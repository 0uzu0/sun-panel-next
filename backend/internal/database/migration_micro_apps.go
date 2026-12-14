package database

import (
	"time"

	"gorm.io/gorm"
)

type MicroAppPackage struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Key         string    `gorm:"size:80;not null;uniqueIndex:idx_micro_app_version" json:"key"`
	Name        string    `gorm:"size:120;not null" json:"name"`
	Version     string    `gorm:"size:40;not null;uniqueIndex:idx_micro_app_version" json:"version"`
	Description string    `gorm:"size:500" json:"description"`
	StoragePath string    `gorm:"size:500;not null" json:"-"`
	SHA256      string    `gorm:"size:64;not null" json:"sha256"`
	Enabled     bool      `gorm:"not null;default:true;index" json:"enabled"`
	UploadedBy  uint      `gorm:"not null;index" json:"uploaded_by"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type MicroAppInstallation struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	UserID    uint      `gorm:"not null;uniqueIndex:idx_user_micro_app" json:"user_id"`
	PackageID uint      `gorm:"not null;uniqueIndex:idx_user_micro_app" json:"package_id"`
	Enabled   bool      `gorm:"not null;default:true" json:"enabled"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func migrateMicroApps(db *gorm.DB) error {
	return db.AutoMigrate(&MicroAppPackage{}, &MicroAppInstallation{})
}
