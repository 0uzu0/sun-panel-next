package database

import "gorm.io/gorm"

// migrateMonitorLayout adds the per-dashboard system monitor layout column.
// The column is nullable on existing rows: an empty value means the frontend
// uses its default cpu/memory/disk order.
func migrateMonitorLayout(db *gorm.DB) error {
	return db.AutoMigrate(&Dashboard{})
}
