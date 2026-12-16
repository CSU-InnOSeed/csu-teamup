package application

import (
	"context"

	"csu-teamup/internal/modules/notification/domain"
	inbox "csu-teamup/internal/modules/notification/infrastructure"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

func (s *Service) Notifications(ctx context.Context, user shared.ID, filter string, limit, offset int) ([]domain.NotificationView, error) {
	if !shared.OneOf(filter, "", "all", "unread", "pending", "responses") {
		return nil, shared.ErrInvalid
	}
	return inbox.List(s.DB.WithContext(ctx), user, filter, limit, offset)
}

func (s *Service) Unread(ctx context.Context, user shared.ID) (int64, error) {
	return inbox.CountUnread(s.DB.WithContext(ctx), user)
}

func (s *Service) ReadNotifications(ctx context.Context, user, id shared.ID) error {
	return inbox.MarkRead(s.DB.WithContext(ctx), user, id, shared.Now())
}

func (s *Service) Notify(tx *gorm.DB, user shared.ID, kind string, ref, recruit shared.ID) error {
	notice := domain.Notification{ID: s.ID(), UserID: user, Type: kind, Reference: ref, RecruitmentID: recruit}
	if err := tx.Create(&notice).Error; err != nil {
		return err
	}
	return s.Enqueue(tx, notice)
}
