package database

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"gorm.io/gorm"
)

type SchemaMigration struct {
	Version   uint      `gorm:"primaryKey;autoIncrement:false"`
	Name      string    `gorm:"size:160;not null"`
	AppliedAt time.Time `gorm:"not null"`
}

// SchemaMigrationLock is a single-row cross-process mutex around the migration
// loop. Without it two instances starting at once (for example a MySQL deploy
// scaled to two replicas) can both decide a migration is pending and apply DDL
// concurrently. SQLite relies on the same row: the primary key rejects the
// second writer, and the winner deletes the row when it is done. A lock older
// than migrationLockStaleAfter is assumed to belong to a crashed process and
// may be taken over.
type SchemaMigrationLock struct {
	Name       string    `gorm:"primaryKey;size:64"`
	Owner      string    `gorm:"size:160;not null"`
	AcquiredAt time.Time `gorm:"not null"`
}

const schemaMigrationLockName = "schema-migration"

var (
	// these are vars so tests can shorten the waits.
	migrationLockTimeout    = 60 * time.Second
	migrationLockPoll       = 200 * time.Millisecond
	migrationLockStaleAfter = 10 * time.Minute
)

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
	{10, "icon_assets", migrateIcons},
	{11, "dashboard_card_endpoints_and_note", migrateDashboardCardEndpoints},
	{12, "appearance_settings", migrateAppearance},
	{13, "micro_app_manifest_v2_and_data", migrateMicroAppPlatform},
	{14, "card_addresses_and_network_rules", migrateNetworkCards},
	{15, "widen_dashboard_card_icon", migrateWidenCardIcon},
	{16, "remove_share_links", migrateRemoveShareLinks},
	{17, "dashboard_monitor_layout", migrateMonitorLayout},
	{18, "remove_docker_integration", migrateRemoveDockerIntegration},
	{19, "lucky_sync", migrateLucky},
	{20, "clear_default_address_labels", migrateClearDefaultAddressLabels},
	{21, "micro_app_widget_cards_and_network_domains", migrateMicroAppDashboardCards},
}

// Migrate applies ordered, application-owned schema versions. It deliberately
// does not import or infer any legacy Sun-Panel schema.
func Migrate(db *gorm.DB) error {
	if err := db.AutoMigrate(&SchemaMigration{}, &SchemaMigrationLock{}); err != nil {
		return fmt.Errorf("create schema migration ledger: %w", err)
	}
	release, err := acquireMigrationLock(db)
	if err != nil {
		return err
	}
	defer release()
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

func migrationLockOwner() string {
	host, _ := os.Hostname()
	return fmt.Sprintf("%s:%d:%d", host, os.Getpid(), time.Now().UnixNano())
}

// acquireMigrationLock waits until this process owns the migration lock. The
// returned release function deletes only this owner's row.
func acquireMigrationLock(db *gorm.DB) (func(), error) {
	owner := migrationLockOwner()
	deadline := time.Now().Add(migrationLockTimeout)
	for {
		now := time.Now().UTC()
		err := db.Create(&SchemaMigrationLock{Name: schemaMigrationLockName, Owner: owner, AcquiredAt: now}).Error
		if err == nil {
			return func() {
				db.Where("name = ? AND owner = ?", schemaMigrationLockName, owner).Delete(&SchemaMigrationLock{})
			}, nil
		}
		if !isMigrationLockConflict(err) {
			return nil, fmt.Errorf("acquire schema migration lock: %w", err)
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("timed out waiting for the schema migration lock held by another instance: %w", err)
		}
		var existing SchemaMigrationLock
		switch findErr := db.Where("name = ?", schemaMigrationLockName).First(&existing).Error; {
		case findErr == nil:
			if now.Sub(existing.AcquiredAt) > migrationLockStaleAfter {
				db.Where("name = ? AND owner = ? AND acquired_at = ?", schemaMigrationLockName, existing.Owner, existing.AcquiredAt).Delete(&SchemaMigrationLock{})
				continue
			}
		case errors.Is(findErr, gorm.ErrRecordNotFound):
			// The other instance released the lock between our insert and read.
			continue
		}
		time.Sleep(migrationLockPoll)
	}
}

func isMigrationLockConflict(err error) bool {
	message := strings.ToLower(err.Error())
	for _, marker := range []string{"unique", "duplicate", "constraint", "locked"} {
		if strings.Contains(message, marker) {
			return true
		}
	}
	return false
}
