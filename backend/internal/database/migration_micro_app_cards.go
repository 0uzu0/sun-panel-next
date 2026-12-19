package database

import "gorm.io/gorm"

// migrateMicroAppDashboardCards backfills the columns the micro app widget
// cards and the platform network proxy need on databases that already ran the
// earlier dashboard and micro app migrations: DashboardCard.MicroAppID and
// MicroAppPackage.NetworkDomains were added to models whose AutoMigrate steps
// are recorded as applied, so existing deployments (for example the v1.11
// SQLite file) miss both columns until this version runs.
func migrateMicroAppDashboardCards(db *gorm.DB) error {
	return db.AutoMigrate(&DashboardCard{}, &MicroAppPackage{})
}
