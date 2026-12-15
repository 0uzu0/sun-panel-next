package httpapi

import (
	"fmt"
	"strings"

	"github.com/0uzu0/sun-panel-next/backend/internal/config"
	"github.com/0uzu0/sun-panel-next/backend/internal/database"
	"github.com/0uzu0/sun-panel-next/backend/internal/security"
	"gorm.io/gorm"
)

// EnsureAdminFromEnv creates the first administrator from
// SUN_PANEL_ADMIN_USERNAME / SUN_PANEL_ADMIN_PASSWORD. It only runs while the
// user table is empty, so later account management stays in the UI and the
// environment variables can be removed after the first boot.
func EnsureAdminFromEnv(db *gorm.DB, cfg config.Config) (bool, error) {
	email := strings.ToLower(strings.TrimSpace(cfg.AdminUsername))
	password := cfg.AdminPassword
	if email == "" && strings.TrimSpace(password) == "" {
		return false, nil
	}
	if email == "" || strings.TrimSpace(password) == "" {
		return false, fmt.Errorf("SUN_PANEL_ADMIN_USERNAME and SUN_PANEL_ADMIN_PASSWORD must be set together")
	}
	var count int64
	if err := db.Model(&database.User{}).Count(&count).Error; err != nil {
		return false, err
	}
	if count > 0 {
		return false, nil
	}
	hash, err := security.HashPassword(password)
	if err != nil {
		return false, fmt.Errorf("SUN_PANEL_ADMIN_PASSWORD: %w", err)
	}
	displayName := email
	if local := strings.SplitN(email, "@", 2)[0]; local != "" {
		displayName = local
	}
	if len([]rune(displayName)) > 100 {
		displayName = string([]rune(displayName)[:100])
	}
	created := false
	err = db.Transaction(func(tx *gorm.DB) error {
		var current int64
		if err := tx.Model(&database.User{}).Count(&current).Error; err != nil {
			return err
		}
		if current != 0 {
			return nil
		}
		user := database.User{Email: email, DisplayName: displayName, PasswordHash: hash, Status: "active"}
		if err := tx.Create(&user).Error; err != nil {
			return err
		}
		var role database.Role
		if err := tx.Where("code = ?", "admin").First(&role).Error; err != nil {
			return err
		}
		if err := tx.Create(&database.UserRole{UserID: user.ID, RoleID: role.ID}).Error; err != nil {
			return err
		}
		created = true
		return nil
	})
	if err != nil {
		return false, err
	}
	return created, nil
}
