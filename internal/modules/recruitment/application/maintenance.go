package application

import (
	"time"

	"csu-teamup/internal/modules/recruitment/domain"
	storage "csu-teamup/internal/platform/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *Service) MaintainRecruitments(db *gorm.DB, t time.Time) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(storage.TeamWriteLock).Error; err != nil {
			return err
		}
		var rows []domain.Recruitment
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where("deadline<=? AND EXISTS (SELECT 1 FROM applications a WHERE a.recruitment_id=recruitments.id AND status='PENDING')", t).
			Order("id").Limit(50).Find(&rows).Error; err != nil {
			return err
		}
		for _, r := range rows {
			if err := s.invalidateApplications(tx, r.ID, "deadline_passed", nil); err != nil {
				return err
			}
		}
		if err := expireInvites(tx, "id IN (SELECT i.id FROM invitations i WHERE i.status='PENDING' AND NOT EXISTS(SELECT 1 FROM active_invitations a WHERE a.id=i.id) ORDER BY id LIMIT 100 FOR UPDATE SKIP LOCKED)"); err != nil {
			return err
		}
		if err := tx.Exec(`UPDATE role_offers SET status='EXPIRED',decided_at=? WHERE id IN (
			SELECT id FROM role_offers WHERE status='PENDING' AND expires_at<=? ORDER BY id LIMIT 100 FOR UPDATE SKIP LOCKED
		)`, t, t).Error; err != nil {
			return err
		}
		return tx.Exec(`UPDATE transfers SET status='INVALIDATED' WHERE id IN (
			SELECT id FROM transfers WHERE status='PENDING' AND expires_at<=? ORDER BY id LIMIT 100 FOR UPDATE SKIP LOCKED
		)`, t).Error
	})
}
