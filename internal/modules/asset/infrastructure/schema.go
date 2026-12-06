package infrastructure

import (
	"csu-teamup/internal/modules/asset/domain"
	"gorm.io/gorm"
)

func Migrate(tx *gorm.DB) error {
	return tx.AutoMigrate(&domain.Asset{})
}
