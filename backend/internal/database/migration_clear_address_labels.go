package database

import "gorm.io/gorm"

// migrateClearDefaultAddressLabels removes the scope name older versions copied
// into the address label. The label is optional and the UI already shows the
// scope, so the copy made every row read "默认 默认".
func migrateClearDefaultAddressLabels(db *gorm.DB) error {
	for _, item := range []struct{ scope, label string }{
		{"default", "默认"},
		{"lan", "内网"},
		{"wan", "外网"},
	} {
		if err := db.Model(&DashboardCardAddress{}).
			Where("scope = ? AND label = ?", item.scope, item.label).
			Update("label", "").Error; err != nil {
			return err
		}
	}
	// Custom scopes used to copy the scope identifier itself into the label.
	return db.Model(&DashboardCardAddress{}).
		Where("scope NOT IN ? AND label = scope", []string{"default", "lan", "wan"}).
		Update("label", "").Error
}
