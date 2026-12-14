package database

import "gorm.io/gorm"

func migrateTrustedAppSources(db *gorm.DB) error {
	return db.AutoMigrate(&TrustedAppSource{})
}
