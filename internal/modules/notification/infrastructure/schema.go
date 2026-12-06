package infrastructure

import (
	"csu-teamup/internal/modules/notification/domain"
	"gorm.io/gorm"
)

func Migrate(tx *gorm.DB) error {
	return tx.AutoMigrate(&domain.Notification{})
}

func AddConstraints(tx *gorm.DB) error {
	for _, statement := range []string{
		"CREATE INDEX notifications_feed ON notifications(user_id,id DESC)",
	} {
		if err := tx.Exec(statement).Error; err != nil {
			return err
		}
	}
	return nil
}
