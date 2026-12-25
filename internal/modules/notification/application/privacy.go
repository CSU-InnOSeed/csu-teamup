package application

import (
	"csu-teamup/internal/modules/notification/domain"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
	"time"
)

func (s *Service) EraseUserData(tx *gorm.DB, user shared.ID) error {
	for _, model := range []any{&domain.Preferences{}, &domain.MailTask{}} {
		if err := tx.Where("user_id=?", user).Delete(model).Error; err != nil {
			return err
		}
	}
	return tx.Where("user_id=?", user).Delete(&domain.Notification{}).Error
}

func (s *Service) PurgeExpired(tx *gorm.DB, at time.Time) error {
	if err := tx.Where("created_at<? AND status NOT IN ('QUEUED','SENDING','RETRY','QQ_WAIT','QQ_SEND')", at.AddDate(0, 0, -30)).Delete(&domain.MailTask{}).Error; err != nil {
		return err
	}
	return tx.Where("created_at<?", at.AddDate(-1, 0, 0)).Delete(&domain.Notification{}).Error
}
