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
	ID          uint   `gorm:"primaryKey" json:"id"`
	Key         string `gorm:"size:80;not null;uniqueIndex:idx_micro_app_version" json:"key"`
	Name        string `gorm:"size:120;not null" json:"name"`
	Version     string `gorm:"size:40;not null;uniqueIndex:idx_micro_app_version" json:"version"`
	Description string `gorm:"size:500" json:"description"`
	StoragePath string `gorm:"size:500;not null" json:"-"`
	SHA256      string `gorm:"size:64;not null" json:"sha256"`
	Size        string `gorm:"size:10;not null;default:'1x1'" json:"size"`
	Entry       string `gorm:"size:200;not null;default:'index.html'" json:"entry"`
	Icon        string `gorm:"size:64" json:"icon"`
	Author      string `gorm:"size:120" json:"author"`
	Homepage    string `gorm:"size:500" json:"homepage"`
	Permissions string `gorm:"size:500" json:"-"`
	// NetworkDomains is the JSON array of hosts a package with the "network"
	// permission may reach through the platform proxy, for example
	// ["api.example.com","*.example.com"]. Empty for packages without network.
	NetworkDomains string `gorm:"size:1000" json:"-"`
	// ManifestVersion and the JSON-encoded declarative fields of manifest v2.
	// Packages uploaded before v2 keep the v1 defaults (version 1, widget form,
	// a single footprint equal to Size, no settings).
	ManifestVersion int       `gorm:"not null;default:1" json:"manifest_version"`
	Forms           string    `gorm:"size:128" json:"-"`
	Sizes           string    `gorm:"size:128" json:"-"`
	Settings        string    `gorm:"type:text" json:"-"`
	Enabled         bool      `gorm:"not null;default:true;index" json:"enabled"`
	UploadedBy      uint      `gorm:"not null;index" json:"uploaded_by"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type MicroAppInstallation struct {
	ID        uint `gorm:"primaryKey" json:"id"`
	UserID    uint `gorm:"not null;uniqueIndex:idx_user_micro_app" json:"user_id"`
	PackageID uint `gorm:"not null;uniqueIndex:idx_user_micro_app" json:"package_id"`
	// Settings holds the per-user overrides of the manifest v2 settings schema
	// as a JSON object keyed by setting key. Defaults live in the package
	// manifest, so an empty value means "use the defaults".
	Settings  string    `gorm:"type:text" json:"-"`
	Enabled   bool      `gorm:"not null;default:true" json:"enabled"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// MicroAppData is the per-user, per-package key/value storage exposed to a
// micro app through the platform bridge. Rows are isolated by both UserID and
// PackageID, so two users installing the same package never see each other's
// data and a second package can never read the first package's keys.
type MicroAppData struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	UserID    uint      `gorm:"not null;uniqueIndex:idx_user_micro_app_data" json:"user_id"`
	PackageID uint      `gorm:"not null;uniqueIndex:idx_user_micro_app_data" json:"package_id"`
	Key       string    `gorm:"size:64;not null;uniqueIndex:idx_user_micro_app_data" json:"key"`
	Value     string    `gorm:"type:text" json:"value"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func migrateMicroApps(db *gorm.DB) error {
	return db.AutoMigrate(&MicroAppPackage{}, &MicroAppInstallation{}, &MicroAppData{})
}

func migrateMicroAppPlatform(db *gorm.DB) error {
	return db.AutoMigrate(&MicroAppPackage{}, &MicroAppInstallation{}, &MicroAppData{})
}
