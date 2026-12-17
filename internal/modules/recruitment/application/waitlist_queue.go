package application

import (
	"errors"
	"time"

	"csu-teamup/internal/modules/recruitment/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Only returned before an ordinary direct join has changed anything. Queue
// maintenance must commit even if that caller is refused the protected seat.
var errQueuePriority = errors.New("queued students have priority")

const activeWait = "status IN ('WAITING','OFFERED','RECONFIRM')"

func waitingFor(db *gorm.DB, id, user shared.ID) (shared.ID, error) {
	var entry shared.ID
	err := db.Table("eligible_waiters").Select("id").Where("user_id=? AND recruitment_id=?", user, id).Scan(&entry).Error
	return entry, err
}

func (s *Service) offer(tx *gorm.DB, r domain.Recruitment, w *domain.WaitEntry, t time.Time) error {
	until := r.ConfirmUntil(t)
	if !until.After(t) || w.Status != "WAITING" {
		return shared.ErrState
	}
	w.Status, w.ActionID, w.OfferedAt, w.ExpiresAt = "OFFERED", s.ID(), &t, &until
	w.Version++
	if err := tx.Save(w).Error; err != nil {
		return err
	}
	return s.Notification.Notify(tx, w.UserID, "WAITLIST_OFFER", w.ActionID, r.ID)
}

func (s *Service) promptCaptain(tx *gorm.DB, r domain.Recruitment, available int) error {
	var previous domain.WaitPrompt
	result := tx.Where("recruitment_id=?", r.ID).Limit(1).Find(&previous)
	if result.Error != nil {
		return result.Error
	}
	if available <= 0 {
		if previous.ID == 0 {
			return nil
		}
		return tx.Delete(&previous).Error
	}
	if previous.ID != 0 && previous.OwnerID == r.OwnerID && previous.Available >= available {
		if previous.Available == available {
			return nil
		}
		return tx.Model(&previous).Update("available", available).Error
	}
	v := domain.WaitPrompt{ID: s.ID(), OwnerID: r.OwnerID, RecruitmentID: r.ID, Available: available, CreatedAt: shared.Now()}
	if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&v).Error; err != nil {
		return err
	}
	return s.Notification.Notify(tx, r.OwnerID, "WAITLIST_CHOOSE", v.ID, r.ID)
}

func (s *Service) reconfirmWait(tx *gorm.DB, w *domain.WaitEntry) error {
	w.ProposedID = ""
	w.Status, w.ActionID, w.ExpiresAt, w.OfferedAt = "RECONFIRM", s.ID(), nil, nil
	w.Version++
	if err := tx.Save(w).Error; err != nil {
		return err
	}
	return s.Notification.Notify(tx, w.UserID, "WAITLIST_RECONFIRM", w.ActionID, w.RecruitmentID)
}

// Caller holds the recruitment row lock. Expire first, then reserve in stable
// order. Do not carry an old offer token across pause, transfer or changed terms.
func (s *Service) syncQueue(tx *gorm.DB, r domain.Recruitment, change string) error {
	if len(r.RolePlan) > 0 {
		if err := closeRoleOffers(tx, r.ID, "INVALIDATED", "id NOT IN (SELECT id FROM active_role_offers WHERE recruitment_id=?)", r.ID); err != nil {
			return err
		}
	}
	if err := s.allocateQueue(tx, r, change); err != nil {
		return err
	}
	if err := s.observeVacancies(tx, r); err != nil {
		return err
	}
	return s.refreshFavorites(tx, r)
}

func (s *Service) allocateQueue(tx *gorm.DB, r domain.Recruitment, change string) error {
	t := shared.Now()
	active := tx.Model(&domain.WaitEntry{}).Where("recruitment_id=?", r.ID).Where(activeWait)
	if r.ActivityStatus != "ACTIVE" || r.ModerationStatus != "NORMAL" || r.RecruitStatus == "CLOSED" || !t.Before(r.Deadline) {
		if err := active.Updates(map[string]any{"status": "INVALIDATED", "decided_at": t, "version": gorm.Expr("version+1")}).Error; err != nil {
			return err
		}
		return tx.Delete(&domain.WaitPrompt{}, "recruitment_id=?", r.ID).Error
	}
	if err := tx.Model(&domain.WaitEntry{}).Where("recruitment_id=? AND status='OFFERED' AND expires_at<=?", r.ID, t).Updates(map[string]any{"status": "EXPIRED", "decided_at": t, "version": gorm.Expr("version+1")}).Error; err != nil {
		return err
	}
	if err := active.Where("NOT EXISTS(SELECT 1 FROM eligible_waiters e WHERE e.id=wait_entries.id)").Updates(map[string]any{"status": "INVALIDATED", "decided_at": t, "version": gorm.Expr("version+1")}).Error; err != nil {
		return err
	}
	var queue []domain.WaitEntry
	if err := tx.Where("recruitment_id=?", r.ID).Where(activeWait).Order("created_at,id").Find(&queue).Error; err != nil {
		return err
	}
	if len(queue) == 0 {
		return tx.Delete(&domain.WaitPrompt{}, "recruitment_id=?", r.ID).Error
	}
	var validOwner bool
	if err := tx.Raw("SELECT EXISTS(SELECT 1 FROM active_students WHERE user_id=?)", r.OwnerID).Scan(&validOwner).Error; err != nil {
		return err
	}
	paused := r.RecruitStatus != "OPEN" || !validOwner
	slots := r.Capacity - r.MemberCount - r.ExternalCount
	for i := range queue {
		w := &queue[i]
		if change == "terms" {
			if err := s.reconfirmWait(tx, w); err != nil {
				return err
			}
		} else if w.Status == "OFFERED" {
			if paused || change == "transfer" {
				w.ProposedID = ""
				w.Status, w.ActionID, w.OfferedAt, w.ExpiresAt = "WAITING", 0, nil, nil
				w.Version++
				if err := tx.Save(w).Error; err != nil {
					return err
				}
			} else {
				slots--
				if w.ExpiresAt.After(r.Deadline) {
					w.ExpiresAt = &r.Deadline
					w.Version++
					if err := tx.Save(w).Error; err != nil {
						return err
					}
				}
			}
		}
	}
	if slots < 0 {
		return shared.Problem(409, "reserved_capacity")
	}
	if paused || slots == 0 {
		return s.promptCaptain(tx, r, 0)
	}
	available := map[string]int{}
	if r.JoinMode == "DIRECT" && len(r.RolePlan) > 0 {
		if err := loadRoles(tx, &r); err != nil {
			return err
		}
		for _, seat := range r.RoleAvailability {
			available[seat.ID] = seat.Target - seat.ExternalCount - seat.Members - seat.Offered
		}
	}
	for i := range queue {
		if queue[i].Status != "WAITING" {
			continue
		}
		if r.JoinMode == "APPLICATION" {
			return s.promptCaptain(tx, r, slots)
		}
		if len(r.RolePlan) > 0 {
			id := queue[i].RoleID
			if available[id] <= 0 {
				continue
			}
			available[id]--
		}
		if err := s.offer(tx, r, &queue[i], t); err != nil {
			return err
		}
		slots--
		if slots == 0 {
			break
		}
	}
	return s.promptCaptain(tx, r, 0)
}

// A revoked identity or a new block must release reservations in this transaction.
// The caller holds the exclusive identity lock.
func (s *Service) refreshWaiters(tx *gorm.DB, user, peer shared.ID) error {
	q := tx.Model(&domain.Recruitment{}).Clauses(clause.Locking{Strength: "UPDATE"})
	if peer != 0 {
		q = q.Where(`EXISTS(SELECT 1 FROM wait_entries w WHERE w.recruitment_id=recruitments.id AND w.status IN ('WAITING','OFFERED','RECONFIRM')
  AND (recruitments.owner_id,w.user_id) IN ((?,?),(?,?)))`, user, peer, peer, user)
	} else {
		q = q.Where(`EXISTS(SELECT 1 FROM wait_entries w WHERE w.recruitment_id=recruitments.id AND w.status IN ('WAITING','OFFERED','RECONFIRM') AND (w.user_id=? OR recruitments.owner_id=?))`, user, user)
	}
	var rows []domain.Recruitment
	if err := q.Order("id").Find(&rows).Error; err != nil {
		return err
	}
	for _, r := range rows {
		if err := s.syncQueue(tx, r, ""); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) MaintainWaitlists(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(storage.TeamWriteLock).Error; err != nil {
			return err
		}
		var rows []domain.Recruitment
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Where(`EXISTS (
  SELECT 1 FROM wait_entries w WHERE w.recruitment_id=recruitments.id AND w.status IN ('WAITING','OFFERED','RECONFIRM')
  AND NOT EXISTS(SELECT 1 FROM eligible_waiters e WHERE e.id=w.id AND (e.running OR w.status<>'OFFERED')))`).Order("id").Limit(100).Find(&rows).Error; err != nil {
			return err
		}
		for _, r := range rows {
			if err := s.syncQueue(tx, r, ""); err != nil {
				return err
			}
		}
		return nil
	})
}
