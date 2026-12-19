package application

import (
	"context"
	teamstore "csu-teamup/internal/modules/recruitment/infrastructure"
	"encoding/json"

	accountdomain "csu-teamup/internal/modules/account/domain"
	campusdomain "csu-teamup/internal/modules/campus/domain"
	"csu-teamup/internal/modules/recruitment/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

func (s *Service) PublicProfile(ctx context.Context, viewer, target, recruit shared.ID) (accountdomain.Profile, error) {
	if recruit == 0 {
		return accountdomain.Profile{}, shared.ErrMissing
	}
	db := s.DB.WithContext(ctx)
	r, m, err := s.Readable(db, viewer, recruit)
	if err != nil {
		return accountdomain.Profile{}, err
	}
	if r.OwnerID == target {
		return s.Account.Profile(db, target)
	}
	other, err := teamstore.CurrentMembership(db, target, recruit)
	if err != nil {
		return accountdomain.Profile{}, err
	}
	if m.ID != 0 && other.ID != 0 {
		return s.Account.Profile(db, target)
	}
	if r.OwnerID == viewer {
		var count int64
		if err := db.Model(&domain.Application{}).Where("recruitment_id=? AND user_id=?", recruit, target).Count(&count).Error; err != nil {
			return accountdomain.Profile{}, err
		}
		if count > 0 {
			return s.Account.Profile(db, target)
		}
	}
	return accountdomain.Profile{}, shared.ErrMissing
}

type MyRecruitment struct {
	ID           shared.ID          `json:"id,string"`
	Status       string             `json:"status"`
	Recruitment  *RecruitmentView   `json:"recruitment,omitempty"`
	Membership   *domain.Membership `json:"membership,omitempty"`
	Reason       string             `json:"reason,omitempty"`
	PendingCount *int64             `json:"pending_count,omitempty"`
}

func (s *Service) MyRecruitments(ctx context.Context, user shared.ID, relation, status string, limit, offset int) ([]MyRecruitment, error) {
	db := s.DB.WithContext(ctx)
	i, err := s.Campus.Identity(db, user)
	if err != nil {
		return nil, err
	}
	items := make([]MyRecruitment, 0)
	if relation == "owned" {
		q := db.Where("owner_id=?", user)
		if status != "" {
			if !shared.OneOf(status, "ACTIVE", "ENDED", "CANCELLED") {
				return nil, shared.ErrInvalid
			}
			q = q.Where("activity_status=?", status)
		}
		var rs []domain.Recruitment
		if err := q.Order("updated_at DESC,id DESC").Limit(limit).Offset(offset).Find(&rs).Error; err != nil {
			return nil, err
		}
		for _, r := range rs {
			item, err := s.myRecruitment(db, r, user, i, nil)
			if err != nil {
				return nil, err
			}
			if item.Recruitment != nil {
				var pending int64
				if r.ActivityStatus == "ACTIVE" && r.RecruitStatus != "CLOSED" && shared.Now().Before(r.Deadline) {
					if err := db.Table("actionable_tasks").Where("recruitment_id=? AND user_id=? AND kind='APPLICATION_PENDING'", r.ID, user).Count(&pending).Error; err != nil {
						return nil, err
					}
				}
				item.PendingCount = &pending
			}
			items = append(items, item)
		}
		return items, nil
	}
	if relation != "joined" || !shared.OneOf(status, "", "current", "history") {
		return nil, shared.ErrInvalid
	}
	q := db.Select("memberships.*").Joins("JOIN recruitments r ON r.id=memberships.recruitment_id").
		Where("memberships.user_id=? AND memberships.role='MEMBER' AND r.owner_id<>?", user, user)
	if status == "history" {
		q = q.Where("(memberships.left_at IS NOT NULL OR r.activity_status<>'ACTIVE')")
	} else {
		q = q.Where("memberships.left_at IS NULL AND r.activity_status='ACTIVE'")
	}
	var memberships []domain.Membership
	if err := q.Order("memberships.id DESC").Limit(limit).Offset(offset).Find(&memberships).Error; err != nil {
		return nil, err
	}
	for _, m := range memberships {
		var r domain.Recruitment
		if err := db.Take(&r, "id=?", m.RecruitmentID).Error; err != nil {
			return nil, err
		}
		item, err := s.myRecruitment(db, r, user, i, &m)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func (s *Service) myRecruitment(db *gorm.DB, r domain.Recruitment, user shared.ID, i campusdomain.Identity, history *domain.Membership) (MyRecruitment, error) {
	item := MyRecruitment{ID: r.ID, Status: r.StateAt(shared.Now()), Membership: history}
	if r.ModerationStatus == "HIDDEN" {
		if user == r.OwnerID {
			item.Reason = r.ModerationReason
		}
		return item, nil
	}
	m, err := teamstore.CurrentMembership(db, user, r.ID)
	if err != nil {
		return item, err
	}
	if m.ID == 0 && !scopeAllows(r, i, shared.Now()) {
		return item, nil
	}
	view, err := s.recruitmentView(db, r, user, i, m)
	if err != nil {
		return item, err
	}
	item.Recruitment = &view
	item.Status = view.Status
	return item, nil
}

type DraftView struct {
	domain.Draft
	Payload RecruitInput `json:"payload"`
}

func (s *Service) Drafts(ctx context.Context, user shared.ID) ([]DraftView, error) {
	var rows []domain.Draft
	if err := s.DB.WithContext(ctx).Where("user_id=?", user).Order("updated_at DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]DraftView, 0, len(rows))
	for _, r := range rows {
		plain, err := s.Cipher.Open(r.Payload)
		if err != nil {
			return nil, err
		}
		view := DraftView{Draft: r}
		if err := json.Unmarshal(plain, &view.Payload); err != nil {
			return nil, err
		}
		if view.Payload.Category == "INTEREST" {
			view.Payload.Category = "OTHER"
		}
		out = append(out, view)
	}
	return out, nil
}

func (s *Service) WriteDraft(ctx context.Context, user, id shared.ID, version int, payload *RecruitInput) (DraftView, error) {
	var d domain.Draft
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if id == 0 {
			status, err := s.Account.LockUserStatus(tx, user)
			if err != nil {
				return err
			}
			if status != "ACTIVE" {
				return shared.ErrForbidden
			}
			var count int64
			if err := tx.Model(&d).Where("user_id=?", user).Count(&count).Error; err != nil {
				return err
			}
			if count >= 10 {
				return shared.Problem(409, "draft_limit_reached")
			}
			d = domain.Draft{ID: s.ID(), UserID: user}
		} else {
			if err := storage.Lock(tx, &d, id); err != nil {
				return err
			}
			if d.UserID != user {
				return shared.ErrMissing
			}
			if d.Version != version {
				return shared.ErrVersion
			}
			if payload == nil {
				return tx.Delete(&d).Error
			}
		}
		if payload == nil {
			return shared.ErrInvalid
		}
		if !shared.OneOf(payload.ContactMode, "", "IN_APP", "EXTERNAL") || payload.ContactMode == "IN_APP" && len(payload.Contacts) != 0 {
			return shared.Problem(422, "contact_choice_required")
		}
		bytes, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		d.Payload, err = s.Cipher.Seal(bytes)
		if err != nil {
			return err
		}
		d.Version++
		if id == 0 {
			return tx.Create(&d).Error
		}
		return tx.Save(&d).Error
	})
	view := DraftView{Draft: d}
	if payload != nil {
		view.Payload = *payload
	}
	return view, err
}

func (s *Service) AccountCounts(db *gorm.DB, user shared.ID) (domain.AccountCounts, error) {
	return teamstore.AccountCounts(db, user)
}
