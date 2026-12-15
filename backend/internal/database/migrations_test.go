package database

import (
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestMigrateIsRepeatable(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:migration-test?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	var users int64
	if err := db.Model(&User{}).Count(&users).Error; err != nil {
		t.Fatal(err)
	}
	if users != 0 {
		t.Fatalf("expected empty user table, got %d", users)
	}
	var versions int64
	if err := db.Model(&SchemaMigration{}).Where("version = ?", 1).Count(&versions).Error; err != nil {
		t.Fatal(err)
	}
	if versions != 1 {
		t.Fatalf("expected one migration record, got %d", versions)
	}
}

func TestMigrateDropsRetiredShareLinksTable(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:migration-remove-share-links?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	// Simulate an existing ledger from v1.5.3, then recreate the table that
	// release left behind and let Migrate run the retirement step again.
	if err := db.Where("version = ?", 16).Delete(&SchemaMigration{}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE TABLE share_links (id integer primary key)").Error; err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	if db.Migrator().HasTable("share_links") {
		t.Fatal("share_links table was not dropped by the retirement migration")
	}
}
