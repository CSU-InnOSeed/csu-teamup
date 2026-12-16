package application

import (
	"context"
	"errors"
	"time"

	"csu-teamup/internal/modules/recruitment/domain"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

type SearchInput struct {
	domain.FilterFields
	HideConflicts bool   `json:"hide_conflicts"`
	Sort          string `json:"sort"`
}

func (s *Service) DiscoveryResume(ctx context.Context, user shared.ID) (*domain.DiscoveryResume, error) {
	var m domain.DiscoveryResume
	err := s.DB.WithContext(ctx).Take(&m, "user_id=? AND expires_at>?", user, shared.Now()).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &m, err
}

func (c Commands) SaveSearch(user shared.ID, in *SearchInput) error {
	if _, err := c.service.Account.LockUserStatus(c.tx, user); err != nil {
		return err
	}
	if in == nil {
		return c.tx.Delete(&domain.DiscoveryResume{}, "user_id=?", user).Error
	}
	if !shared.OneOf(in.Sort, "", "start") {
		return shared.ErrInvalid
	}
	if in.FilterFields != (domain.FilterFields{}) {
		if err := in.Normalize(); err != nil {
			return err
		}
	}
	ok, err := validFilter(c.tx, user, in.FilterFields)
	if err != nil {
		return err
	}
	if !ok {
		return shared.Problem(409, "subscription_needs_update")
	}
	return c.tx.Save(&domain.DiscoveryResume{UserID: user, FilterFields: in.FilterFields, Sort: in.Sort, HideConflicts: in.HideConflicts, ExpiresAt: shared.Now().Add(14 * 24 * time.Hour)}).Error
}
