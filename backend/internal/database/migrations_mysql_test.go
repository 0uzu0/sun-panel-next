package database

import (
	"os"
	"testing"

	mysqlDriver "gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestMySQLVersionedMigrations(t *testing.T) {
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("TEST_MYSQL_DSN is not configured")
	}
	db, err := gorm.Open(mysqlDriver.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open test MySQL: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	if err := Migrate(db); err != nil {
		t.Fatalf("first migration: %v", err)
	}
	if err := Migrate(db); err != nil {
		t.Fatalf("idempotent migration rerun: %v", err)
	}
	var count int64
	if err := db.Model(&SchemaMigration{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if want := int64(len(schemaMigrations)); count != want {
		t.Fatalf("migration ledger has %d entries, want %d", count, want)
	}
	if !db.Migrator().HasColumn(&DashboardCard{}, "IsPublic") {
		t.Fatal("public card column was not created")
	}
	if !db.Migrator().HasTable(&QuickNote{}) {
		t.Fatal("notes table missing")
	}
	if db.Migrator().HasTable("micro_app_packages") || db.Migrator().HasTable("trusted_app_sources") {
		t.Fatal("retired micro-app tables should not exist")
	}
	for _, column := range []string{"url", "url_lan", "url_wan", "note"} {
		if !db.Migrator().HasColumn(&DashboardCard{}, column) {
			t.Fatalf("dashboard card column %s was not created", column)
		}
	}
	if !db.Migrator().HasTable(&IconAsset{}) {
		t.Fatal("icon-asset table missing")
	}
	if db.Migrator().HasTable("share_links") {
		t.Fatal("retired share-links table should not exist")
	}
}
