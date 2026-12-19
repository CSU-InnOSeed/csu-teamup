package application

import (
	"context"
	"errors"

	"csu-teamup/internal/modules/recruitment/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

// Share intentionally constructs an allowlist rather than serializing a
// recruitment, its fields map, attachments or the caller's capabilities.
func (s *Service) Share(ctx context.Context, user, id shared.ID) (map[string]any, error) {
	db := s.DB.WithContext(ctx)
	r, _, err := s.Readable(db, user, id)
	if err != nil {
		return nil, err
	}
	if r.ActivityStatus != "ACTIVE" {
		return nil, shared.ErrMissing
	}
	out := map[string]any{"title": "麓伴 · 组队邀请", "path": "/recruitments/" + shared.Number(id)}
	if r.Visibility != "PUBLIC" {
		return out, nil
	}
	state, err := s.effectiveState(db, &r, shared.Now())
	if err != nil {
		return nil, err
	}
	out["title"] = r.Title
	place := r.SchoolName
	if r.LocationType == "ONLINE" {
		place = "线上"
	}
	public := map[string]any{
		"category": r.Category, "place": place, "start_at": r.StartAt, "end_at": r.EndAt,
		"time_type": r.TimeType, "time_note": r.TimeNote, "deadline": r.Deadline,
		"remaining_count": summary(r, state).Remaining, "role": r.Extra["role"], "status": state,
	}
	if r.Seeking {
		public["seeking"] = true
		public["place"] = r.SchoolName
		delete(public, "remaining_count")
	}
	if r.TimeType == "WEEKLY" {
		slots, err := remainingSlots(db, r, shared.Now())
		if err != nil {
			return nil, err
		}
		// Posters show only the next confirmed date, never an obsolete rule.
		public["sessions"] = []domain.Slot{}
		if len(slots) > 0 {
			public["sessions"] = []domain.Slot{{StartAt: slots[0].StartAt, EndAt: slots[0].EndAt}}
			if slots[0].LocationType == "ONLINE" {
				public["place"] = "线上"
			} else {
				public["place"] = r.SchoolName
			}
		}
		delete(public, "start_at")
		delete(public, "end_at")
	}
	out["public"] = public
	return out, nil
}

type ResumeView struct {
	domain.ResumeIntent
	Team *TeamSummary `json:"team,omitempty"`
}

func (s *Service) Resumes(ctx context.Context, user shared.ID) ([]ResumeView, error) {
	tx := s.DB.WithContext(ctx)
	var intents []domain.ResumeIntent
	err := tx.Where("user_id=? AND expires_at>?", user, shared.Now()).Order("created_at DESC").Limit(10).Find(&intents).Error
	if err != nil {
		return nil, err
	}
	out := make([]ResumeView, 0, len(intents))
	for _, item := range intents {
		v := ResumeView{ResumeIntent: item}
		r, _, err := s.Readable(tx, user, item.RecruitmentID)
		if err == nil {
			state, err := s.effectiveState(tx, &r, shared.Now())
			if err != nil {
				return nil, err
			}
			v.Team = summary(r, state)
		} else if !errors.Is(err, shared.ErrMissing) {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// Snapshot only the disposition and target ID. Applying or joining clears the
// intent and must not erase the denominator of the return rate.
func (s *Service) RecordResumeTargets(tx *gorm.DB, user shared.ID) error {
	var intents []domain.ResumeIntent
	if err := tx.Where("user_id=? AND expires_at>?", user, shared.Now()).Find(&intents).Error; err != nil {
		return err
	}
	for _, v := range intents {
		state := "AVAILABLE"
		team, _, err := s.Readable(tx, user, v.RecruitmentID)
		if errors.Is(err, shared.ErrMissing) || errors.Is(err, shared.ErrForbidden) {
			state = "UNAVAILABLE"
		} else if err != nil {
			return err
		} else if team.ActivityStatus != "ACTIVE" || team.RecruitStatus == "CLOSED" || !shared.Now().Before(team.Deadline) {
			state = "ENDED"
		}
		if err := storage.Observe(tx, user, "resume_target", v.RecruitmentID, state); err != nil {
			return err
		}
	}
	return nil
}

func clearResume(tx *gorm.DB, user, id shared.ID) error {
	return tx.Delete(&domain.ResumeIntent{}, "user_id=? AND recruitment_id=?", user, id).Error
}
func (s *Service) SetResume(ctx context.Context, user, id shared.ID, save bool) error {
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(storage.TeamWriteLock).Error; err != nil {
			return err
		}
		status, err := s.Account.LockUserStatus(tx, user)
		if err != nil {
			return err
		}
		if status != "ACTIVE" {
			return shared.ErrForbidden
		}
		if !save {
			return clearResume(tx, user, id)
		}
		now := shared.Now()
		// No foreign key or existence check. An unverified student cannot use
		// this operation to probe a restricted or discontinued invitation.
		var total int64
		var duplicate bool
		err = tx.Raw(`SELECT EXISTS(SELECT 1 FROM resume_intents WHERE user_id=? AND recruitment_id=? AND expires_at>?)
 OR EXISTS(SELECT 1 FROM memberships WHERE user_id=? AND recruitment_id=? AND left_at IS NULL)
 OR EXISTS(SELECT 1 FROM applications WHERE user_id=? AND recruitment_id=? AND status='PENDING')`, user, id, now, user, id, user, id).Scan(&duplicate).Error
		if err != nil || duplicate {
			return err
		}
		if err := tx.Model(&domain.ResumeIntent{}).Where("user_id=? AND expires_at>?", user, now).Count(&total).Error; err != nil {
			return err
		}
		if total >= 10 {
			return shared.Problem(409, "resume_limit")
		}
		if err := clearResume(tx, user, id); err != nil {
			return err
		}
		return tx.Create(&domain.ResumeIntent{UserID: user, RecruitmentID: id, CreatedAt: now, ExpiresAt: now.AddDate(0, 0, 14)}).Error
	})
}
