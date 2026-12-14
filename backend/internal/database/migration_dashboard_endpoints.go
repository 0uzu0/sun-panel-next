package database

import "gorm.io/gorm"

// migrateDashboardCardEndpoints adds the multi-endpoint and private-note
// columns to existing dashboards. AutoMigrate only adds the missing columns, so
// running it again on an up-to-date schema is a no-op.
func migrateDashboardCardEndpoints(db *gorm.DB) error {
	return db.AutoMigrate(&DashboardCard{})
}
