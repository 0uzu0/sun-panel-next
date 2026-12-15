package database

import "gorm.io/gorm"

// migrateAppearance seeds the appearance settings introduced with wallpaper
// support. Values are plain strings: wallpaper_type is one of
// none|image|gradient, wallpaper_url is an http(s) image URL or a gradient
// preset name.
func migrateAppearance(db *gorm.DB) error {
	if err := db.AutoMigrate(&SystemSetting{}); err != nil {
		return err
	}
	defaults := []SystemSetting{
		{Key: "wallpaper_type", Value: "none"},
		{Key: "wallpaper_url", Value: ""},
	}
	for _, setting := range defaults {
		if err := db.Where("`key` = ?", setting.Key).FirstOrCreate(&setting).Error; err != nil {
			return err
		}
	}
	return nil
}
