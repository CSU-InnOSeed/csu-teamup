package application

import (
	"context"
	"strings"

	"csu-teamup/internal/modules/recruitment/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *Service) Moderation(ctx context.Context, admin, id shared.ID, hide bool, reason string) error {
	if hide && !shared.ValidLength(strings.TrimSpace(reason), 1, 300) {
		return shared.ErrInvalid
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(storage.TeamWriteLock).Error; err != nil {
			return err
		}
		var r domain.Recruitment
		if err := storage.Lock(tx, &r, id); err != nil {
			return err
		}
		if hide {
			if r.ModerationStatus == "HIDDEN" {
				return nil
			}
			if err := s.hide(tx, r, reason); err != nil {
				return err
			}
			return s.Governance.Audit(tx, admin, "recruitment_hidden", id, reason)
		}
		if r.ModerationStatus == "NORMAL" {
			return nil
		}
		r.ModerationStatus = "NORMAL"
		r.ModerationReason = ""
		if r.RecruitStatus == "OPEN" {
			r.RecruitStatus = "PAUSED"
		}
		r.Version++
		if err := tx.Save(&r).Error; err != nil {
			return err
		}
		if err := s.notifyMembers(tx, r, "RECRUITMENT_RESTORED", id); err != nil {
			return err
		}
		return s.Governance.Audit(tx, admin, "recruitment_restored", id, "")
	})
}

func (s *Service) hide(tx *gorm.DB, r domain.Recruitment, reason string) error {
	if err := skipCalendarMail(tx.Where("recruitment_id=?", r.ID)); err != nil {
		return err
	}
	r.ModerationStatus = "HIDDEN"
	r.ModerationReason = reason
	if r.RecruitStatus == "OPEN" {
		r.RecruitStatus = "PAUSED"
	}
	r.Version++
	if err := tx.Save(&r).Error; err != nil {
		return err
	}
	if err := s.invalidateApplications(tx, r.ID, "recruitment_hidden", nil); err != nil {
		return err
	}
	if err := s.syncQueue(tx, r, ""); err != nil {
		return err
	}
	if err := tx.Model(&domain.Transfer{}).Where("recruitment_id=? AND status='PENDING'", r.ID).Update("status", "INVALIDATED").Error; err != nil {
		return err
	}
	return s.notifyMembers(tx, r, "RECRUITMENT_HIDDEN", r.ID)
}

func (s *Service) DetachUser(tx *gorm.DB, user shared.ID, removed bool, reason string) error {
	if err := s.refreshWaiters(tx, user, 0); err != nil {
		return err
	}
	if err := disableCard(tx, user); err != nil {
		return err
	}
	var rs []domain.Recruitment
	err := tx.Clauses(clause.Locking{Strength: "UPDATE", Table: clause.Table{Name: "recruitments"}}).
		Joins("JOIN memberships m ON m.recruitment_id=recruitments.id").
		Where("m.user_id=? AND m.left_at IS NULL AND m.role='MEMBER' AND recruitments.activity_status='ACTIVE'", user).Order("recruitments.id").Find(&rs).Error
	if err != nil {
		return err
	}
	for _, r := range rs {
		if err := s.endMembership(tx, r, user, removed, reason); err != nil {
			return err
		}
		if removed {
			if err := s.Notification.Notify(tx, r.OwnerID, "MEMBER_REMOVED_BY_ADMIN", r.ID, r.ID); err != nil {
				return err
			}
		}
	}
	t := shared.Now()
	status := "WITHDRAWN"
	if removed {
		status = "INVALIDATED"
	}
	return tx.Model(&domain.Application{}).Where("user_id=? AND status='PENDING'", user).
		Updates(map[string]any{"status": status, "reason": reason, "decided_at": t}).Error
}

func (s *Service) PauseOwned(tx *gorm.DB, user shared.ID) error {
	if err := tx.Model(&domain.Favorite{}).Where("recruitment_id IN (SELECT id FROM recruitments WHERE owner_id=? AND activity_status='ACTIVE' AND recruit_status='OPEN')", user).Update("last_state", "PAUSED").Error; err != nil {
		return err
	}
	if err := disableCard(tx, user); err != nil {
		return err
	}
	if err := tx.Model(&domain.Recruitment{}).Where("owner_id=? AND activity_status='ACTIVE' AND recruit_status='OPEN'", user).
		Updates(map[string]any{"recruit_status": "PAUSED", "version": gorm.Expr("version+1")}).Error; err != nil {
		return err
	}
	if err := s.refreshWaiters(tx, user, 0); err != nil {
		return err
	}
	return tx.Model(&domain.Transfer{}).Where("(from_user=? OR to_user=?) AND status='PENDING'", user, user).Update("status", "INVALIDATED").Error
}

func (s *Service) AdminRecruitments(ctx context.Context, p Browse, status string, limit, offset int) ([]map[string]any, error) {
	db := s.DB.WithContext(ctx)
	q := db.Model(&domain.Recruitment{})
	if p.School != 0 {
		q = q.Where("school_id=?", p.School)
	}
	if p.City != 0 {
		q = q.Where("city_id=?", p.City)
	}
	if p.Category != "" {
		q = q.Where("category=?", p.Category)
	}
	if status != "" {
		q = q.Where("moderation_status=? OR recruit_status=? OR activity_status=?", status, status, status)
	}
	var rows []domain.Recruitment
	if err := q.Order("id DESC").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		result, err := s.adminRecruitment(db, r)
		if err != nil {
			return nil, err
		}
		out = append(out, result)
	}
	return out, nil
}

func (s *Service) AdminRecruitment(ctx context.Context, id shared.ID) (map[string]any, error) {
	db := s.DB.WithContext(ctx)
	var r domain.Recruitment
	if err := db.Take(&r, "id=?", id).Error; err != nil {
		return nil, storage.Missing(err)
	}
	return s.adminRecruitment(db, r)
}

func (s *Service) adminRecruitment(db *gorm.DB, r domain.Recruitment) (map[string]any, error) {
	kinds := make([]string, 0)
	err := db.Model(&domain.Contact{}).Where("recruitment_id=?", r.ID).Order("id").Pluck("type", &kinds).Error
	return map[string]any{"recruitment": r, "moderation_reason": r.ModerationReason, "contact_types": kinds}, err
}

func (s *Service) HideOwned(tx *gorm.DB, id shared.ID) error {
	var owned []domain.Recruitment
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("owner_id=? AND activity_status='ACTIVE' AND moderation_status='NORMAL'", id).Order("id").Find(&owned).Error; err != nil {
		return err
	}
	for _, r := range owned {
		if err := s.hide(tx, r, "owner_account_restricted"); err != nil {
			return err
		}
	}
	return nil
}
