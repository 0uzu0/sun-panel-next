package database

import "gorm.io/gorm"

// migrateRemoveShareLinks retires the share-link feature that shipped in
// v1.2.0. Share links are no longer generated or served, so their table is
// dropped on both fresh installs and upgrades. The old v9 migration is gone;
// existing ledgers keep their v9 row, while fresh installs simply move on.
func migrateRemoveShareLinks(db *gorm.DB) error {
	if !db.Migrator().HasTable("share_links") {
		return nil
	}
	return db.Migrator().DropTable("share_links")
}
