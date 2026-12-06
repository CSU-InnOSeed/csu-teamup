package application

import (
	"csu-teamup/internal/modules/account/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

func (s *Service) CompleteExpiredDeletions(tx *gorm.DB, at time.Time) error {
	var users []domain.User
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
		Where("status='DELETION_PENDING' AND deletion_requested_at <= ?", at.AddDate(0, 0, -6)).Limit(50).Find(&users).Error; err != nil {
		return err
	}
	for _, u := range users {
		if err := s.completeDeletion(tx, u); err != nil {
			return err
		}
		if err := s.Governance.Audit(tx, 0, "account_complete-deletion", u.ID, "scheduled"); err != nil {
			return err
		}
	}
	return nil
}
