package database

import (
	"time"

	"gorm.io/gorm"
)

type User struct {
	ID           uint       `gorm:"primaryKey"`
	Email        string     `gorm:"size:254;not null;uniqueIndex"`
	DisplayName  string     `gorm:"size:100;not null"`
	PasswordHash string     `gorm:"size:255;not null"`
	Status       string     `gorm:"size:24;not null;default:active;index"`
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type Role struct {
	ID          uint   `gorm:"primaryKey"`
	Code        string `gorm:"size:64;not null;uniqueIndex"`
	Name        string `gorm:"size:100;not null"`
	Description string `gorm:"size:255"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type Permission struct {
	ID          uint   `gorm:"primaryKey"`
	Code        string `gorm:"size:100;not null;uniqueIndex"`
	Description string `gorm:"size:255"`
}

type UserRole struct {
	UserID uint `gorm:"primaryKey"`
	RoleID uint `gorm:"primaryKey"`
}

type RolePermission struct {
	RoleID       uint   `gorm:"primaryKey"`
	PermissionID uint   `gorm:"primaryKey"`
}

type UserSession struct {
	ID        uint      `gorm:"primaryKey"`
	UserID    uint      `gorm:"not null;index"`
	TokenHash string    `gorm:"size:64;not null;uniqueIndex"`
	ExpiresAt time.Time `gorm:"not null;index"`
	CreatedAt time.Time
	RevokedAt *time.Time
	User      User `gorm:"constraint:OnDelete:CASCADE"`
}

func migrateIdentity(db *gorm.DB) error {
	if err := db.AutoMigrate(&User{}, &Role{}, &Permission{}, &UserRole{}, &RolePermission{}, &UserSession{}); err != nil {
		return err
	}
	roles := []Role{
		{Code: "admin", Name: "Administrator", Description: "Full system administration"},
		{Code: "user", Name: "User", Description: "Standard authenticated user"},
	}
	for _, role := range roles {
		if err := db.Where("code = ?", role.Code).FirstOrCreate(&role).Error; err != nil {
			return err
		}
	}
	permissions := []Permission{
		{Code: "system.admin", Description: "Manage system settings and users"},
		{Code: "dashboard.read", Description: "Read dashboards"},
		{Code: "dashboard.write", Description: "Manage owned dashboards"},
	}
	for _, permission := range permissions {
		if err := db.Where("code = ?", permission.Code).FirstOrCreate(&permission).Error; err != nil {
			return err
		}
	}
	var standard Role
	if err := db.Where("code = ?", "user").First(&standard).Error; err != nil {
		return err
	}
	for _, code := range []string{"dashboard.read", "dashboard.write"} {
		var permission Permission
		if err := db.Where("code = ?", code).First(&permission).Error; err != nil {
			return err
		}
		link := RolePermission{RoleID: standard.ID, PermissionID: permission.ID}
		if err := db.FirstOrCreate(&link, link).Error; err != nil {
			return err
		}
	}
	var admin Role
	if err := db.Where("code = ?", "admin").First(&admin).Error; err != nil {
		return err
	}
	var all []Permission
	if err := db.Find(&all).Error; err != nil {
		return err
	}
	for _, permission := range all {
		link := RolePermission{RoleID: admin.ID, PermissionID: permission.ID}
		if err := db.FirstOrCreate(&link, link).Error; err != nil {
			return err
		}
	}
	return nil
}

func migrateDefaultUserPermissions(db *gorm.DB) error {
	var standard Role
	if err := db.Where("code = ?", "user").First(&standard).Error; err != nil {
		return err
	}
	for _, code := range []string{"dashboard.read", "dashboard.write"} {
		var permission Permission
		if err := db.Where("code = ?", code).First(&permission).Error; err != nil {
			return err
		}
		link := RolePermission{RoleID: standard.ID, PermissionID: permission.ID}
		if err := db.FirstOrCreate(&link, link).Error; err != nil {
			return err
		}
	}
	return nil
}
