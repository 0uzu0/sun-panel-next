package database

import (
	"fmt"
	"time"

	"gorm.io/gorm"
)

type SchemaMigration struct {
	Version   uint      `gorm:"primaryKey;autoIncrement:false"`
	Name      string    `gorm:"size:160;not null"`
	AppliedAt time.Time `gorm:"not null"`
}

type schemaMigration struct {
	version uint
	name    string
	apply   func(*gorm.DB) error
}

// schemaMigrations is the ordered, application-owned schema history. It is a
// package-level value so tests can assert that the ledger matches the code.
var schemaMigrations = []schemaMigration{
	{1, "identity_and_sessions", migrateIdentity},
	{2, "dashboard_engine", migrateDashboard},
	{3, "platform_app_center_settings_audit", migratePlatform},
	{4, "user_scoped_quick_notes", migrateQuickNotes},
	{5, "isolated_micro_app_packages", migrateMicroApps},
	{6, "public_dashboard_cards", migratePublicCards},
	{7, "trusted_micro_app_sources", migrateTrustedAppSources},
	{8, "default_user_dashboard_permissions", migrateDefaultUserPermissions},
	{9, "share_links", migrateShares},
	{10, "icon_assets", migrateIcons},
	{11, "dashboard_card_endpoints_and_note", migrateDashboardCardEndpoints},
}

// Migrate applies ordered, application-owned schema versions. It deliberately
// does not import or infer any legacy Sun-Panel schema.
func Migrate(db *gorm.DB) error {
	if err := db.AutoMigrate(&SchemaMigration{}); err != nil {
		return fmt.Errorf("create schema migration ledger: %w", err)
	}
	for _, migration := range schemaMigrations {
		var count int64
		if err := db.Model(&SchemaMigration{}).Where("version = ?", migration.version).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			continue
		}
		// MySQL implicitly commits most DDL statements. Keep each migration
		// idempotent and record its version only after the migration succeeds.
		if err := migration.apply(db); err != nil {
			return fmt.Errorf("apply schema migration %d (%s): %w", migration.version, migration.name, err)
		}
		if err := db.Create(&SchemaMigration{
			Version: migration.version, Name: migration.name, AppliedAt: time.Now().UTC(),
		}).Error; err != nil {
			return fmt.Errorf("record schema migration %d (%s): %w", migration.version, migration.name, err)
		}
	}
	return nil
}
