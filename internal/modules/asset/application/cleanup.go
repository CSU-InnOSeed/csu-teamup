package application

import (
	"context"
	"time"

	"csu-teamup/internal/modules/asset/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

func (s *Service) FailedAssets(ctx context.Context, limit, offset int) ([]map[string]any, error) {
	rows := make([]struct {
		ID                shared.ID `json:"id,string"`
		Purpose           string    `json:"purpose"`
		DeleteFailures    int       `json:"attempts"`
		NextDeleteAttempt time.Time `json:"retry_at"`
	}, 0)
	err := s.DB.WithContext(ctx).Model(&domain.Asset{}).Select("id,purpose,delete_failures,next_delete_attempt").Where("delete_failures>0").Order("delete_failures DESC,id").Limit(limit).Offset(offset).Scan(&rows).Error
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		out = append(out, map[string]any{"id": shared.Number(r.ID), "purpose": r.Purpose, "attempts": r.DeleteFailures, "retry_at": r.NextDeleteAttempt})
	}
	return out, err
}

func (s *Service) RetryAsset(ctx context.Context, admin, id shared.ID) error {
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var a domain.Asset
		if err := storage.Lock(tx, &a, id); err != nil {
			return err
		}
		if a.DeleteFailures == 0 {
			return shared.ErrState
		}
		if err := tx.Model(&a).Update("next_delete_attempt", shared.Now()).Error; err != nil {
			return err
		}
		return s.Governance.Audit(tx, admin, "retry_asset_cleanup", id, "")
	})
}
