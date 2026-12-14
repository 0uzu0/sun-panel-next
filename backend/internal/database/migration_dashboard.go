package database

import ("time"; "gorm.io/gorm")

type Dashboard struct {
 ID uint `gorm:"primaryKey"`
 UserID uint `gorm:"not null;uniqueIndex:idx_dashboard_user_name"`
 Name string `gorm:"size:100;not null;uniqueIndex:idx_dashboard_user_name"`
 SortOrder int `gorm:"not null;default:0"`
 CreatedAt time.Time
 UpdatedAt time.Time
 Groups []DashboardGroup `gorm:"foreignKey:DashboardID"`
}
type DashboardGroup struct {
 ID uint `gorm:"primaryKey"`
 DashboardID uint `gorm:"not null;index"`
 UserID uint `gorm:"not null;index"`
 Title string `gorm:"size:100;not null"`
 SortOrder int `gorm:"not null;default:0"`
 CreatedAt time.Time
 UpdatedAt time.Time
 Cards []DashboardCard `gorm:"foreignKey:GroupID"`
}
type DashboardCard struct {
 ID uint `gorm:"primaryKey"`
 GroupID uint `gorm:"not null;index"`
 UserID uint `gorm:"not null;index"`
 Title string `gorm:"size:120;not null"`
 URL string `gorm:"size:2048"`
 Description string `gorm:"size:500"`
 Icon string `gorm:"size:32"`
 Kind string `gorm:"size:24;not null;default:link"`
 Size string `gorm:"size:8;not null;default:1x1"`
 SortOrder int `gorm:"not null;default:0"`
 CreatedAt time.Time
 UpdatedAt time.Time
}
func migrateDashboard(db *gorm.DB) error {
 return db.AutoMigrate(&Dashboard{}, &DashboardGroup{}, &DashboardCard{})
}
