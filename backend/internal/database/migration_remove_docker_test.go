package database

import (
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestMigrateRemoveDockerIntegrationRetiresCardsIdempotently(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&DashboardCard{}, &DashboardCardAddress{}, &SystemSetting{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&SystemSetting{Key: "docker_integration_enabled", Value: "true"}).Error; err != nil {
		t.Fatal(err)
	}
	card := DashboardCard{GroupID: 1, UserID: 9, Title: "Docker", Kind: "docker", Size: "1x1", IsPublic: true, Icon: "docker"}
	if err := db.Create(&card).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&DashboardCardAddress{CardID: card.ID, UserID: 9, Label: "old", Scope: "default", URL: "http://192.168.1.5", SortOrder: 0}).Error; err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := migrateRemoveDockerIntegration(db); err != nil {
			t.Fatal(err)
		}
	}
	var stored DashboardCard
	if err := db.First(&stored, card.ID).Error; err != nil {
		t.Fatal(err)
	}
	if stored.Kind != "note" || stored.URL != "" || stored.URLLan != "" || stored.URLWan != "" || stored.IsPublic || stored.Note == "" {
		t.Fatalf("unexpected converted card: %+v", stored)
	}
	var settings int64
	if err := db.Model(&SystemSetting{}).Where("`key` = ?", "docker_integration_enabled").Count(&settings).Error; err != nil {
		t.Fatal(err)
	}
	if settings != 0 {
		t.Fatalf("docker setting was not removed: %d rows", settings)
	}
	var addresses int64
	if err := db.Model(&DashboardCardAddress{}).Where("card_id = ?", card.ID).Count(&addresses).Error; err != nil {
		t.Fatal(err)
	}
	if addresses != 0 {
		t.Fatalf("docker card addresses were not removed: %d rows", addresses)
	}
}
