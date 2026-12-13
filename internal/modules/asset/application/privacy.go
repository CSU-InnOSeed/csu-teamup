package application

import (
	"csu-teamup/internal/modules/asset/domain"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
	"time"
)

func (s *Service) EraseUserData(tx *gorm.DB, user shared.ID) error {
	now := shared.Now()
	if err := tx.Model(&domain.Asset{}).Where("owner_id=? AND purpose=?", user, domain.AssetFeedback).
		Updates(map[string]any{"delete_after": now, "next_delete_attempt": now}).Error; err != nil {
		return err
	}
	return tx.Model(&domain.Asset{}).Where("owner_id=? AND purpose IN ?", user,
		[]string{domain.AssetAvatar, domain.AssetVerification, domain.AssetContact, domain.AssetReport}).
		Update("next_delete_attempt", shared.Now()).Error
}

func (s *Service) ReleaseRecruitmentAssets(tx *gorm.DB, id shared.ID, at time.Time) error {
	return tx.Model(&domain.Asset{}).Where("parent_id=? AND purpose IN ?", id, []string{domain.AssetRecruitment, domain.AssetContact}).
		Updates(map[string]any{"delete_after": at, "parent_id": 0}).Error
}
