package application

import (
	"context"
	"fmt"

	notificationdomain "csu-teamup/internal/modules/notification/domain"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

func (s *Service) ReviewMail(ctx context.Context) (notificationdomain.ReviewMailSetting, error) {
	return s.Notification.ReviewMail(s.DB.WithContext(ctx))
}

func (s *Service) SetReviewMail(ctx context.Context, admin shared.ID, enabled bool, version int) (notificationdomain.ReviewMailSetting, error) {
	var result notificationdomain.ReviewMailSetting
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		result, err = s.Notification.SetReviewMail(tx, enabled, version)
		if err != nil {
			return err
		}
		return s.Audit(tx, admin, "verification_review_mail_updated", 1, fmt.Sprintf("enabled=%t version=%d", enabled, result.Version))
	})
	return result, err
}
