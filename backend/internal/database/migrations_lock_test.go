package database

import (
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func migrationLockTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func TestMigrateReleasesItsLock(t *testing.T) {
	db := migrationLockTestDB(t)
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	var count int64
	if err := db.Model(&SchemaMigrationLock{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("migration lock row was left behind: %d", count)
	}
}

func TestMigrateWaitsForALiveLock(t *testing.T) {
	db := migrationLockTestDB(t)
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&SchemaMigrationLock{Name: schemaMigrationLockName, Owner: "other", AcquiredAt: time.Now().UTC()}).Error; err != nil {
		t.Fatal(err)
	}
	originalTimeout, originalPoll := migrationLockTimeout, migrationLockPoll
	migrationLockTimeout, migrationLockPoll = 150*time.Millisecond, 10*time.Millisecond
	defer func() { migrationLockTimeout, migrationLockPoll = originalTimeout, originalPoll }()
	err := Migrate(db)
	if err == nil || !strings.Contains(err.Error(), "schema migration lock") {
		t.Fatalf("expected a lock timeout, got %v", err)
	}
}

func TestMigrateTakesOverAStaleLock(t *testing.T) {
	db := migrationLockTestDB(t)
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&SchemaMigrationLock{Name: schemaMigrationLockName, Owner: "crashed", AcquiredAt: time.Now().UTC().Add(-24 * time.Hour)}).Error; err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db); err != nil {
		t.Fatalf("stale lock should be taken over: %v", err)
	}
	var count int64
	if err := db.Model(&SchemaMigrationLock{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("stale lock should be gone, got %d", count)
	}
}
