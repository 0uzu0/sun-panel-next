package database

import "gorm.io/gorm"

func migratePublicCards(db *gorm.DB) error {
	return db.AutoMigrate(&DashboardCard{})
}
