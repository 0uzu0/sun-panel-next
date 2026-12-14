package database

import (
	"time"

	"gorm.io/gorm"
)

// MicroAppPackage is an uploaded micro app archive. Size, Entry, Icon, Author,
// Homepage and Permissions are the declarative capabilities the package asked
// for in its manifest; Permissions is a JSON array string (for example
// ["notes.read"]) because the SQLite and MySQL schemas must stay portable.
type MicroAppPackage struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Key         string    `gorm:"size:80;not null;uniqueIndex:idx_micro_app_version" json:"key"`
	Name        string    `gorm:"size:120;not null" json:"name"`
	Version     string    `gorm:"size:40;not null;uniqueIndex:idx_micro_app_version" json:"version"`
	Description string    `gorm:"size:500" json:"description"`
	StoragePath string    `gorm:"size:500;not null" json:"-"`
	SHA256      string    `gorm:"size:64;not null" json:"sha256"`
	Size        string    `gorm:"size:10;not null;default:'1x1'" json:"size"`
	Entry       string    `gorm:"size:200;not null;default:'index.html'" json:"entry"`
	Icon        string    `gorm:"size:64" json:"icon"`
	Author      string    `gorm:"size:120" json:"author"`
	Homepage    string    `gorm:"size:500" json:"homepage"`
	Permissions string    `gorm:"size:500" json:"-"`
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
