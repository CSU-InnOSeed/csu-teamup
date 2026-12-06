package application

import (
	"time"

	assetdomain "csu-teamup/internal/modules/asset/domain"
	"csu-teamup/internal/modules/campus/domain"
	storage "csu-teamup/internal/platform/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *Service) MaintainVerifications(db *gorm.DB, t time.Time) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(storage.IdentityWriteLock).Error; err != nil {
			return err
		}
		var identities []domain.Identity
		if err := tx.Where("revoked_at IS NULL AND valid_until<=? AND expiry_notified_at IS NULL", t).Order("valid_until").Limit(50).Find(&identities).Error; err != nil {
			return err
		}
		for _, i := range identities {
			if err := s.Recruitment.PauseOwned(tx, i.UserID); err != nil {
				return err
			}
			if err := s.Notification.Notify(tx, i.UserID, "VERIFICATION_EXPIRED", i.VerificationID, 0); err != nil {
				return err
			}
			if err := tx.Model(&i).Update("expiry_notified_at", t).Error; err != nil {
				return err
			}
		}
		var vs []domain.Verification
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Where("status='PENDING' AND review_by<=?", t).
			Order("id").Limit(50).Find(&vs).Error; err != nil {
			return err
		}
		for _, v := range vs {
			if err := tx.Model(&v).Updates(map[string]any{"status": "REJECTED", "version": v.Version + 1, "decided_at": t, "reason": "review_timed_out"}).Error; err != nil {
				return err
			}
			if err := s.Bindings.ExtendAssets(tx, assetdomain.AssetVerification, v.ID, t.AddDate(0, 0, 30)); err != nil {
				return err
			}
			if err := s.Notification.Notify(tx, v.UserID, "VERIFICATION_REJECTED", v.ID, 0); err != nil {
				return err
			}
		}
		return nil
	})
}
