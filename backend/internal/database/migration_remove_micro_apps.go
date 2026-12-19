package database

import "gorm.io/gorm"

// migrateRemoveMicroApps retires the micro-app platform (static packages,
// per-user installations and data, trusted sources). Uploaded packages and
// their tables are dropped on both fresh installs and upgrades; dashboard
// cards that referenced a package become note cards so their titles and
// icons are not lost. The v5/v7/v13/v21 migrations are gone from the ledger;
// existing ledgers keep those rows, while fresh installs simply move on.
func migrateRemoveMicroApps(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		// 微应用卡片转为文本卡片，避免标题与图标随删包丢失。
		if err := tx.Model(&DashboardCard{}).Where("kind = ?", "micro_app").Updates(map[string]any{
			"kind":      "note",
			"is_public": false,
		}).Error; err != nil {
			return err
		}
		for _, table := range []string{"micro_app_packages", "micro_app_installations", "micro_app_data", "trusted_app_sources"} {
			if tx.Migrator().HasTable(table) {
				if err := tx.Migrator().DropTable(table); err != nil {
					return err
				}
			}
		}
		if tx.Migrator().HasColumn(&DashboardCard{}, "micro_app_id") {
			if err := tx.Migrator().DropColumn(&DashboardCard{}, "micro_app_id"); err != nil {
				return err
			}
		}
		return tx.Where("`key` = ?", "micro_app_upload_enabled").Delete(&SystemSetting{}).Error
	})
}
