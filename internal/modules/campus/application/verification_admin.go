package application

import (
	"context"
	"strings"

	"csu-teamup/internal/modules/campus/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

func (s *Service) RevokeIdentity(ctx context.Context, admin, user shared.ID, reason string) error {
	if !shared.ValidLength(strings.TrimSpace(reason), 1, 300) {
		return shared.ErrInvalid
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(storage.IdentityWriteLock).Error; err != nil {
			return err
		}
		i, err := s.Identity(tx, user)
		if err != nil {
			return err
		}
		if i.UserID == 0 {
			return shared.ErrMissing
		}
		if i.RevokedAt != nil {
			return nil
		}
		if err := tx.Model(&i).Update("revoked_at", shared.Now()).Error; err != nil {
			return err
		}
		if err := s.Recruitment.PauseOwned(tx, user); err != nil {
			return err
		}
		if err := s.Notification.Notify(tx, user, "VERIFICATION_REVOKED", i.VerificationID, 0); err != nil {
			return err
		}
		return s.Governance.Audit(tx, admin, "verification_revoked", user, reason)
	})
}

func (s *Service) VerificationQueue(ctx context.Context, status string, limit, offset int) ([]domain.Verification, error) {
	q := s.DB.WithContext(ctx).Model(&domain.Verification{})
	if status != "" {
		q = q.Where("status=?", status)
	}
	out := make([]domain.Verification, 0)
	err := q.Order("created_at,id").Limit(limit).Offset(offset).Find(&out).Error
	return out, err
}
