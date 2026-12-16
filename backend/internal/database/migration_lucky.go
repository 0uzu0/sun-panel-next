package database

import "gorm.io/gorm"

// migrateLucky adds the Lucky sync columns to dashboard_cards. Existing cards
// keep an empty rule id and stay untouched by syncs.
func migrateLucky(db *gorm.DB) error {
	return db.AutoMigrate(&DashboardCard{})
}
