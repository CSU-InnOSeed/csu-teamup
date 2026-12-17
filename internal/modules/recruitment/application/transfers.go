package application

import (
	"context"
	teamstore "csu-teamup/internal/modules/recruitment/infrastructure"
	"time"

	"csu-teamup/internal/modules/recruitment/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

type TransferInput struct {
	ContactMode string         `json:"contact_mode,omitempty"`
	Target      shared.ID      `json:"user_id,string"`
	Version     int            `json:"version"`
	Contacts    []ContactInput `json:"contacts"`
}

func (s *Service) transferCandidate(tx *gorm.DB, r domain.Recruitment, user shared.ID) error {
	i, err := s.Campus.RequireCampus(tx, user)
	if err != nil {
		return err
	}
	m, err := teamstore.CurrentMembership(tx, user, r.ID)
	if err != nil {
		return err
	}
	if m.ID == 0 || user == r.OwnerID || i.SchoolID != r.SchoolID || i.CityID != r.CityID {
		return shared.Problem(409, "transfer_candidate_ineligible")
	}
	return nil
}

func (c Commands) StartTransfer(user, id shared.ID, in TransferInput) (domain.Transfer, error) {
	s, tx := c.service, c.tx
	var r domain.Recruitment
	if err := storage.Lock(tx, &r, id); err != nil {
		return domain.Transfer{}, err
	}
	if r.OwnerID != user {
		return domain.Transfer{}, shared.ErrMissing
	}
	if r.ActivityStatus != "ACTIVE" || r.ModerationStatus != "NORMAL" {
		return domain.Transfer{}, shared.ErrState
	}
	if r.Version != in.Version {
		return domain.Transfer{}, shared.ErrVersion
	}
	if _, err := s.Campus.RequireCampus(tx, user); err != nil {
		return domain.Transfer{}, err
	}
	if err := s.transferCandidate(tx, r, in.Target); err != nil {
		return domain.Transfer{}, err
	}
	if err := tx.Model(&domain.Transfer{}).Where("recruitment_id=? AND status='PENDING' AND expires_at<=?", id, shared.Now()).Update("status", "INVALIDATED").Error; err != nil {
		return domain.Transfer{}, err
	}
	var count int64
	if err := tx.Model(&domain.Transfer{}).Where("recruitment_id=? AND status='PENDING'", id).Count(&count).Error; err != nil {
		return domain.Transfer{}, err
	}
	if count != 0 {
		return domain.Transfer{}, shared.Problem(409, "transfer_pending")
	}
	t := domain.Transfer{ID: s.ID(), RecruitmentID: id, FromUser: user, ToUser: in.Target, Status: "PENDING", Version: 1, ExpiresAt: shared.Now().Add(24 * time.Hour)}
	if err := tx.Create(&t).Error; err != nil {
		return t, err
	}
	return t, s.Notification.Notify(tx, t.ToUser, "TRANSFER_PENDING", t.ID, id)
}

func (c Commands) DecideTransfer(user, id shared.ID, action string, in TransferInput) (domain.Transfer, error) {
	s, tx := c.service, c.tx
	var t domain.Transfer
	if err := tx.Take(&t, "id=?", id).Error; err != nil {
		return t, storage.Missing(err)
	}
	var r domain.Recruitment
	if err := storage.Lock(tx, &r, t.RecruitmentID); err != nil {
		return t, err
	}
	if err := storage.Lock(tx, &t, id); err != nil {
		return t, err
	}
	if (action == "withdraw" && user != t.FromUser) || (action != "withdraw" && user != t.ToUser) {
		return t, shared.ErrMissing
	}
	want := map[string]string{"withdraw": "WITHDRAWN", "reject": "REJECTED", "accept": "ACCEPTED"}[action]
	if t.Status == want {
		return t, nil
	}
	if t.Status != "PENDING" {
		return t, shared.ErrState
	}
	if t.Version != in.Version {
		return t, shared.ErrVersion
	}
	if !shared.Now().Before(t.ExpiresAt) || r.ActivityStatus != "ACTIVE" || r.ModerationStatus != "NORMAL" || r.OwnerID != t.FromUser {
		want = "INVALIDATED"
	}
	if want == "ACCEPTED" {
		if _, err := s.Campus.RequireCampus(tx, r.OwnerID); err != nil {
			return t, err
		}
		if err := s.transferCandidate(tx, r, user); err != nil {
			return t, err
		}
		mode, err := contactChoice(in.ContactMode, in.Contacts)
		if err != nil {
			return t, err
		}
		if err := s.replaceContacts(tx, user, r.ID, in.Contacts); err != nil {
			return t, err
		}
		if err := tx.Model(&domain.Membership{}).Where("recruitment_id=? AND user_id=? AND left_at IS NULL", r.ID, t.FromUser).Update("role", "MEMBER").Error; err != nil {
			return t, err
		}
		if err := tx.Model(&domain.Membership{}).Where("recruitment_id=? AND user_id=? AND left_at IS NULL", r.ID, t.ToUser).Update("role", "OWNER").Error; err != nil {
			return t, err
		}
		if err := tx.Model(&r).Updates(map[string]any{"owner_id": user, "version": r.Version + 1, "contact_mode": mode}).Error; err != nil {
			return t, err
		}
		if err := s.transferApplications(tx, r.ID, user); err != nil {
			return t, err
		}
		r.OwnerID = user
		if err := s.syncQueue(tx, r, "transfer"); err != nil {
			return t, err
		}
		if err := s.notifyMembers(tx, r, "TRANSFER_ACCEPTED", t.ID); err != nil {
			return t, err
		}
	} else {
		recipient := t.FromUser
		if action == "withdraw" {
			recipient = t.ToUser
		}
		if err := s.Notification.Notify(tx, recipient, "TRANSFER_"+want, t.ID, r.ID); err != nil {
			return t, err
		}
	}
	t.Status = want
	t.Version++
	return t, tx.Save(&t).Error
}

func (s *Service) Transfer(ctx context.Context, user, id shared.ID) (domain.Transfer, error) {
	var t domain.Transfer
	err := s.DB.WithContext(ctx).Take(&t, "id=? AND (from_user=? OR to_user=?)", id, user, user).Error
	now := shared.Now()
	t.ServerTime = &now
	if err == nil && t.Status == "PENDING" && !now.Before(t.ExpiresAt) {
		t.Status = "INVALIDATED"
	}
	return t, storage.Missing(err)
}
