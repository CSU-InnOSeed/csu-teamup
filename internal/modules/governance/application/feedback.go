package application

import (
	"context"
	"strings"
	"time"

	assetdomain "csu-teamup/internal/modules/asset/domain"
	"csu-teamup/internal/modules/governance/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

type FeedbackInput struct {
	Message string   `json:"message"`
	Assets  []string `json:"asset_ids"`
}

type FeedbackDetail struct {
	domain.Feedback
	Assets []string `json:"asset_ids"`
}

func (in FeedbackInput) validate() (string, []shared.ID, error) {
	message := strings.TrimSpace(in.Message)
	if (message == "" && len(in.Assets) == 0) || len(in.Assets) > 3 || !shared.ValidLength(message, 0, 1000) {
		return "", nil, shared.ErrInvalid
	}
	ids, err := shared.ParseIDs(in.Assets)
	return message, ids, err
}

func (s *Service) SubmitFeedback(ctx context.Context, user shared.ID, in FeedbackInput) (domain.Feedback, error) {
	message, ids, err := in.validate()
	if err != nil {
		return domain.Feedback{}, err
	}
	if err := s.Limiter.Limit(ctx, "feedback:"+shared.Number(user), time.Hour, 10); err != nil {
		return domain.Feedback{}, err
	}
	item := domain.Feedback{ID: s.ID(), UserID: user, Message: message, ImageCount: len(ids), Status: "OPEN"}
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		status, err := s.Account.LockUserStatus(tx, user)
		if err != nil {
			return err
		}
		if status != "ACTIVE" {
			return shared.ErrForbidden
		}
		if err := tx.Create(&item).Error; err != nil {
			return err
		}
		return s.Bindings.BindAssets(tx, user, item.ID, assetdomain.AssetFeedback, ids)
	})
	return item, err
}

// Only the admin routes pass zero to select feedback from all users.
func (s *Service) feedbackQuery(ctx context.Context, user shared.ID) *gorm.DB {
	q := s.DB.WithContext(ctx).Model(&domain.Feedback{})
	if user != 0 {
		q = q.Where("user_id = ?", user)
	}
	return q
}

func (s *Service) FeedbackList(ctx context.Context, user shared.ID, status string, limit, offset int) ([]domain.Feedback, error) {
	if !shared.OneOf(status, "", "OPEN", "RESOLVED") {
		return nil, shared.ErrInvalid
	}
	q := s.feedbackQuery(ctx, user)
	if status != "" {
		q = q.Where("status = ?", status)
	}
	rows := make([]domain.Feedback, 0)
	err := q.Order("id DESC").Limit(limit).Offset(offset).Find(&rows).Error
	return rows, err
}

func (s *Service) FeedbackDetail(ctx context.Context, user, id shared.ID) (FeedbackDetail, error) {
	var item FeedbackDetail
	if err := s.feedbackQuery(ctx, user).Take(&item.Feedback, "id = ?", id).Error; err != nil {
		return item, storage.Missing(err)
	}
	ids, err := s.Bindings.AssetIDs(s.DB.WithContext(ctx), assetdomain.AssetFeedback, id)
	item.Assets = ids
	return item, err
}

func (s *Service) ResolveFeedback(ctx context.Context, admin, id shared.ID, resolution string) error {
	resolution = strings.TrimSpace(resolution)
	if !shared.ValidLength(resolution, 1, 500) {
		return shared.ErrInvalid
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var item domain.Feedback
		if err := storage.Lock(tx, &item, id); err != nil {
			return err
		}
		if item.Status != "OPEN" {
			return shared.ErrState
		}
		now := shared.Now()
		if err := tx.Model(&item).Updates(map[string]any{
			"status": "RESOLVED", "resolution": resolution, "decided_at": now,
		}).Error; err != nil {
			return err
		}
		if err := s.Bindings.ExtendAssets(tx, assetdomain.AssetFeedback, id, now.AddDate(0, 0, 90)); err != nil {
			return err
		}
		if err := s.Audit(tx, admin, "feedback_resolved", id, ""); err != nil {
			return err
		}
		return s.Notification.Notify(tx, item.UserID, "FEEDBACK_RESOLVED", id, 0)
	})
}
