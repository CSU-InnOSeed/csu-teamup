package infrastructure

import (
	"csu-teamup/internal/modules/notification/domain"
	"gorm.io/gorm"
)

func Migrate(tx *gorm.DB) error {
	return tx.AutoMigrate(&domain.Notification{})
}

func MigrateMail(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&domain.Preferences{}, &domain.MailTask{}); err != nil {
		return err
	}
	return tx.Exec("CREATE UNIQUE INDEX IF NOT EXISTS mail_pending_group ON mail_tasks(group_key) WHERE group_key<>'' AND status='QUEUED'").Error
}

func MigrateReviewMail(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&domain.ReviewMailSetting{}); err != nil {
		return err
	}
	return tx.Create(&domain.ReviewMailSetting{ID: 1, Enabled: true, Version: 1}).Error
}

func MigrateReviewQQ(tx *gorm.DB) error {
	return tx.AutoMigrate(&domain.ReviewMailSetting{})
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
