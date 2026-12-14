package database

import "time"

type TrustedAppSource struct {
	ID uint `gorm:"primaryKey" json:"id"`
	Name string `gorm:"size:120;not null" json:"name"`
	URL string `gorm:"size:2048;not null;uniqueIndex" json:"url"`
	Enabled bool `gorm:"not null;default:true;index" json:"enabled"`
	CreatedBy uint `gorm:"not null" json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
package database

import "gorm.io/gorm"

func migrateTrustedAppSources(db *gorm.DB) error {
	return db.AutoMigrate(&TrustedAppSource{})
}
