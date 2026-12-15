package database

import "gorm.io/gorm"

// migrateWidenCardIcon widens dashboard_cards.icon so it can hold an uploaded
// icon asset URL ("/api/v1/uploads/icons/<sha256>.<ext>", about 90 characters)
// or a longer Iconify/emoji value. Earlier deployments created the column as
// size:32, which rejected every uploaded icon when a card was saved.
func migrateWidenCardIcon(db *gorm.DB) error {
	return db.AutoMigrate(&DashboardCard{})
}
