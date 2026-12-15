package database

import (
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestMigrateNetworkCardsBackfillsLegacyColumnsIdempotently(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&DashboardCard{}, &DashboardCardAddress{}, &NetworkRule{}); err != nil {
		t.Fatal(err)
	}
	card := DashboardCard{GroupID: 1, UserID: 9, Title: "Legacy", URL: "https://primary.example", URLLan: "http://192.168.1.5", URLWan: "https://wan.example", Kind: "link", Size: "1x1"}
	if err := db.Create(&card).Error; err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := migrateNetworkCards(db); err != nil {
			t.Fatal(err)
		}
	}
	var rows []DashboardCardAddress
	if err := db.Where("card_id = ?", card.ID).Order("sort_order asc").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || rows[0].Scope != "default" || rows[1].Scope != "lan" || rows[2].Scope != "wan" {
		t.Fatalf("unexpected backfill rows: %+v", rows)
	}
}
