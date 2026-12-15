package database

import (
	"strings"

	"gorm.io/gorm"
)

// migrateRemoveDockerIntegration retires Docker container cards. The feature
// relied on a mounted Docker socket; cards created while it existed become
// private text cards so their titles and icons are not lost on upgrade.
func migrateRemoveDockerIntegration(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("`key` = ?", "docker_integration_enabled").Delete(&SystemSetting{}).Error; err != nil {
			return err
		}
		var cards []DashboardCard
		if err := tx.Where("kind = ?", "docker").Find(&cards).Error; err != nil {
			return err
		}
		for _, card := range cards {
			updates := map[string]any{
				"kind":      "note",
				"url":       "",
				"url_lan":   "",
				"url_wan":   "",
				"is_public": false,
			}
			if strings.TrimSpace(card.Description) == "" && strings.TrimSpace(card.Note) == "" {
				updates["note"] = "Docker 集成已停用，原容器卡片已转换为文本卡片。"
			}
			if err := tx.Model(&DashboardCard{}).Where("id = ?", card.ID).Updates(updates).Error; err != nil {
				return err
			}
			if err := tx.Where("card_id = ?", card.ID).Delete(&DashboardCardAddress{}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
