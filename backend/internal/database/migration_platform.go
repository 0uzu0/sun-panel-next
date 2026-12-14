package database

import (
	"time"

	"gorm.io/gorm"
)

type AppInstallation struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	UserID    uint      `gorm:"not null;uniqueIndex:idx_user_app" json:"user_id"`
	AppKey    string    `gorm:"size:80;not null;uniqueIndex:idx_user_app" json:"app_key"`
	Enabled   bool      `gorm:"not null;default:true" json:"enabled"`
	Config    string    `gorm:"type:text" json:"config"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type SystemSetting struct {
	Key       string    `gorm:"primaryKey;size:100" json:"key"`
	Value     string    `gorm:"type:text;not null" json:"value"`
	UpdatedAt time.Time `json:"updated_at"`
}

type AuditEvent struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	UserID    uint      `gorm:"index" json:"user_id"`
	Action    string    `gorm:"size:100;not null;index" json:"action"`
	Resource  string    `gorm:"size:160" json:"resource"`
	IPAddress string    `gorm:"size:64" json:"ip_address"`
	CreatedAt time.Time `gorm:"index" json:"created_at"`
}

func migratePlatform(db *gorm.DB) error {
	if err := db.AutoMigrate(&AppInstallation{}, &SystemSetting{}, &AuditEvent{}); err != nil {
		return err
	}
	var permission Permission
	if err := db.Where("code = ?", "system.read").FirstOrCreate(&permission, Permission{Code: "system.read", Description: "Read system runtime status"}).Error; err != nil {
		return err
	}
	var admin Role
	if err := db.Where("code = ?", "admin").First(&admin).Error; err != nil {
		return err
	}
	link := RolePermission{RoleID: admin.ID, PermissionID: permission.ID}
	if err := db.FirstOrCreate(&link, link).Error; err != nil {
		return err
	}
	defaults := []SystemSetting{
		{Key: "public_access_enabled", Value: "false"},
		{Key: "docker_integration_enabled", Value: "false"},
		{Key: "micro_app_upload_enabled", Value: "true"},
	}
	for _, setting := range defaults {
		if err := db.Where("`key` = ?", setting.Key).FirstOrCreate(&setting).Error; err != nil {
			return err
		}
	}
	return nil
}
