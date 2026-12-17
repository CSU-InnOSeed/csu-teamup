package application

import (
	"context"
	"errors"
	"strings"
	"time"

	chatstore "csu-teamup/internal/modules/chat/infrastructure"
	"csu-teamup/internal/modules/recruitment/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

type WaitInput struct {
	RoleID    string    `json:"role_id"`
	Version   int       `json:"version"`
	ConvertID shared.ID `json:"convert_id,string,omitempty"`
	Role      string    `json:"role"`
	Skills    []string  `json:"skills"`
}

type WaitDecision struct {
	RoleID          string    `json:"role_id"`
	ConfirmConflict bool      `json:"confirm_conflict"`
	Version         int       `json:"version"`
	ActionID        shared.ID `json:"action_id,string,omitempty"`
}

func (s *Service) waitCapabilities(tx *gorm.DB, r domain.Recruitment, user shared.ID, state string, c *Capabilities) error {
	entry, err := waitingFor(tx, r.ID, user)
	if err != nil {
		return err
	}
	if entry != 0 {
		c.WaitID = entry
		return nil
	}
	if state != "FULL" {
		return nil
	}
	var result struct {
		Allowed       bool
		ApplicationID shared.ID
	}
	err = tx.Raw(`SELECT NOT EXISTS (SELECT 1 FROM memberships WHERE recruitment_id=? AND user_id=? AND (left_at IS NULL OR removed))
 AND NOT EXISTS(SELECT 1 FROM applications WHERE recruitment_id=? AND user_id=? AND (status='REJECTED' OR (status='PENDING' AND reconfirm)))
 AND NOT EXISTS(SELECT 1 FROM chat_blocks WHERE (blocker_id,blocked_id) IN ((?,?),(?,?))) AS allowed,
 (SELECT id FROM applications WHERE recruitment_id=? AND user_id=? AND status='PENDING') AS application_id`,
		r.ID, user, r.ID, user, r.OwnerID, user, user, r.OwnerID, r.ID, user).Scan(&result).Error
	if err != nil {
		return err
	}
	c.CanWait = result.Allowed
	if c.CanWait {
		c.ConvertID = result.ApplicationID
	}
	return nil
}

func (c Commands) RegisterWait(user, id shared.ID, in WaitInput) (domain.WaitEntry, error) {
	var w domain.WaitEntry
	var r domain.Recruitment
	tx, s := c.tx, c.service
	if err := storage.Lock(tx, &r, id); err != nil {
		return w, err
	}
	if err := s.eligibility(tx, r, user); err != nil {
		return w, err
	}
	if r.Version != in.Version {
		return w, shared.ErrVersion
	}
	if err := s.syncQueue(tx, r, ""); err != nil {
		return w, err
	}
	if invite, err := pendingInvite(tx, id, user); err != nil {
		return w, err
	} else if invite != 0 {
		return w, shared.Problem(409, "invitation_pending")
	}
	state, err := s.effectiveState(tx, &r, shared.Now())
	if err != nil {
		return w, err
	}
	var cap Capabilities
	if err := s.waitCapabilities(tx, r, user, state, &cap); err != nil {
		return w, err
	}
	if cap.WaitID != 0 {
		err := tx.Take(&w, "id=?", cap.WaitID).Error
		return w, err
	}
	if !cap.CanWait {
		return w, shared.Problem(409, "wait_unavailable")
	}
	if cap.ConvertID != in.ConvertID {
		return w, shared.Problem(409, "wait_confirm_application")
	}
	fields := domain.CardFields{Role: in.Role, Skills: in.Skills}
	if len(r.RolePlan) > 0 {
		name, err := roleSeat(r, in.RoleID, true)
		if err != nil {
			return w, err
		}
		fields.Role = name
	} else if in.RoleID != "" {
		return w, shared.ErrInvalid
	}
	if err := fields.Validate(false); err != nil {
		return w, err
	}
	if in.ConvertID != 0 {
		var a domain.Application
		if err := storage.Lock(tx, &a, in.ConvertID); err != nil {
			return w, err
		}
		if a.UserID != user || a.RecruitmentID != id || a.Status != "PENDING" || a.Reconfirm {
			return w, shared.ErrState
		}
		if err := tx.Model(&a).Update("wait_request", "CONVERTED").Error; err != nil {
			return w, err
		}
		if err := s.applicationResult(tx, a, "WITHDRAWN", "converted_to_waitlist"); err != nil {
			return w, err
		}
	}
	w = domain.WaitEntry{ID: s.ID(), UserID: user, RecruitmentID: id, Status: "WAITING", Version: 1, Role: fields.Role, Skills: fields.Skills, CreatedAt: shared.Now()}
	w.RoleID = in.RoleID
	if err := tx.Create(&w).Error; err != nil {
		return w, err
	}
	return w, clearResume(tx, user, id)
}

func (c Commands) WaitQuestion(user, id shared.ID, ask bool) error {
	tx, s := c.tx, c.service
	a, r, err := lockApplication(tx, id)
	if err != nil {
		return err
	}
	if ask && r.OwnerID != user || !ask && a.UserID != user {
		return shared.ErrMissing
	}
	if !pending(a, r, shared.Now()) {
		return shared.ErrState
	}
	if !ask {
		if a.WaitRequest != "ASKED" {
			return shared.ErrState
		}
		return tx.Model(&a).Update("wait_request", "DECLINED").Error
	}
	if a.WaitRequest != "" {
		return nil
	}
	if _, err := s.Campus.RequireCampus(tx, user); err != nil {
		return err
	}
	if err := s.eligibility(tx, r, a.UserID); err != nil {
		return err
	}
	state, err := s.effectiveState(tx, &r, shared.Now())
	if err != nil {
		return err
	}
	var cap Capabilities
	if err := s.waitCapabilities(tx, r, a.UserID, state, &cap); err != nil {
		return err
	}
	if !cap.CanWait || cap.ConvertID != id {
		return shared.Problem(409, "wait_unavailable")
	}
	if err := tx.Model(&a).Update("wait_request", "ASKED").Error; err != nil {
		return err
	}
	return s.Notification.Notify(tx, a.UserID, "WAITLIST_ASK", a.ID, r.ID)
}

func (c Commands) DecideWait(user, id shared.ID, action string, in WaitDecision) (domain.WaitEntry, error) {
	tx, s := c.tx, c.service
	var w domain.WaitEntry
	var r domain.Recruitment
	if err := tx.Select("recruitment_id").Take(&w, "id=?", id).Error; err != nil {
		return w, storage.Missing(err)
	}
	if err := storage.Lock(tx, &r, w.RecruitmentID); err != nil {
		return w, err
	}
	if err := s.syncQueue(tx, r, ""); err != nil {
		return w, err
	}
	if err := storage.Lock(tx, &w, id); err != nil {
		return w, err
	}
	owner := action == "offer"
	if owner && (user != r.OwnerID || r.JoinMode != "APPLICATION") || !owner && user != w.UserID {
		return domain.WaitEntry{}, shared.ErrMissing
	}
	if !w.Open() {
		if owner {
			return domain.WaitEntry{}, shared.ErrState
		}
		return w, nil
	}
	if w.Version != in.Version {
		return w, shared.ErrVersion
	}
	t := shared.Now()
	if action != "withdraw" {
		if _, err := s.Campus.RequireCampus(tx, r.OwnerID); err != nil {
			return w, err
		}
		if err := s.eligibility(tx, r, w.UserID); err != nil {
			return w, err
		}
		if r.RecruitStatus != "OPEN" || !r.Deadline.After(t) || r.ModerationStatus != "NORMAL" || r.ActivityStatus != "ACTIVE" {
			return w, shared.ErrState
		}
		blocked, err := chatstore.Blocked(tx, r.OwnerID, w.UserID)
		if err != nil {
			return w, err
		}
		if blocked {
			return w, shared.ErrMissing
		}
	}
	switch action {
	case "offer":
		if w.Status != "WAITING" {
			return w, shared.ErrState
		}
		if err := s.joinable(tx, &r); err != nil {
			return w, err
		}
		if len(r.RolePlan) > 0 {
			if in.RoleID != "" && in.RoleID != w.RoleID {
				w.ProposedID = in.RoleID
			}
			if _, err := roleSeat(r, w.OfferedRole(), false); err != nil {
				return w, err
			}
		}
		if err := s.offer(tx, r, &w, t); err != nil {
			return w, err
		}
		return w, s.syncQueue(tx, r, "")
	case "reconfirm":
		if w.Status != "RECONFIRM" || w.ActionID != in.ActionID || in.ActionID == 0 {
			return w, shared.ErrState
		}
		if len(r.RolePlan) > 0 {
			role, ok := r.Role(in.RoleID)
			if !ok {
				return w, shared.Problem(409, "role_changed")
			}
			w.RoleID, w.Role = role.ID, role.Name
		} else {
			w.RoleID = ""
		}
		w.Status, w.ActionID = "WAITING", 0
	case "withdraw":
		w.DecidedAt = &t
		if w.Status == "OFFERED" {
			if w.ActionID != in.ActionID {
				return w, shared.ErrVersion
			}
			w.Status = "DECLINED"
		} else {
			w.Status = "WITHDRAWN"
		}
	case "accept":
		if err := acknowledgeOverlap(tx, user, r.ID, in.ConfirmConflict); err != nil {
			return w, err
		}
		if !w.CanAccept(in.ActionID, shared.Now()) || r.MemberCount+r.ExternalCount >= r.Capacity {
			return w, shared.ErrState
		}
		if err := loadRoles(tx, &r); err != nil {
			return w, err
		}
		if len(r.RolePlan) > 0 && in.RoleID != w.OfferedRole() {
			return w, shared.Problem(409, "role_changed")
		}
		w.Status, w.DecidedAt = "ACCEPTED", &t
	default:
		return w, shared.ErrInvalid
	}
	w.Version++
	if err := tx.Save(&w).Error; err != nil {
		return w, err
	}
	if w.Status == "ACCEPTED" {
		if err := filledByWaiter(tx, r.ID, t); err != nil {
			return w, err
		}
		if err := s.addMember(tx, r, user, t, w.OfferedRole(), true); err != nil {
			return w, err
		}
		if err := s.Notification.Notify(tx, user, "WAITLIST_JOINED", w.ID, r.ID); err != nil {
			return w, err
		}
		return w, s.Notification.Notify(tx, r.OwnerID, "WAITLIST_ACCEPTED", w.ID, r.ID)
	}
	if err := s.syncQueue(tx, r, ""); err != nil {
		return w, err
	}
	err := tx.Take(&w, "id=?", id).Error
	return w, err
}

type WaitView struct {
	domain.WaitEntry
	Team       *TeamSummary `json:"team,omitempty"`
	Name       string       `json:"name,omitempty"`
	Position   int64        `json:"position,omitempty"`
	ServerTime time.Time    `json:"server_time"`
	CanOffer   bool         `json:"can_offer"`
}

func (s *Service) Waitlist(ctx context.Context, user, team, focus, token shared.ID, limit, offset int) ([]WaitView, error) {
	db := s.DB.WithContext(ctx)
	q := db.Model(&domain.WaitEntry{})
	if team != 0 {
		var r domain.Recruitment
		if err := db.Take(&r, "id=? AND owner_id=? AND moderation_status='NORMAL' AND activity_status='ACTIVE'", team, user).Error; err != nil {
			return nil, storage.Missing(err)
		}
		if _, err := s.Campus.RequireCampus(db, user); err != nil {
			return nil, err
		}
		q = q.Where("recruitment_id=? AND id IN (SELECT id FROM eligible_waiters WHERE recruitment_id=?)", team, team).Order("created_at,id")
	} else {
		q = q.Where("user_id=?", user).Order("id DESC")
	}
	if focus != 0 {
		q = q.Where("id=?", focus)
		offset = 0
	}
	if token != 0 {
		q = q.Where("action_id=?", token)
		offset = 0
	}
	var rows []domain.WaitEntry
	if err := q.Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]WaitView, 0, len(rows))
	for _, w := range rows {
		v := WaitView{WaitEntry: w, ServerTime: shared.Now()}
		r, _, err := s.Readable(db, user, w.RecruitmentID)
		if err != nil && !errors.Is(err, shared.ErrMissing) {
			return nil, err
		}
		if err == nil {
			state, err := s.effectiveState(db, &r, v.ServerTime)
			if err != nil {
				return nil, err
			}
			v.Team = summary(r, state)
			v.CanOffer = team != 0 && r.JoinMode == "APPLICATION" && state == "OPEN" && w.Status == "WAITING"
		}
		if w.Open() {
			current, err := waitingFor(db, w.RecruitmentID, w.UserID)
			if err != nil {
				return nil, err
			}
			if current != w.ID {
				if w.Status == "OFFERED" && w.ExpiresAt != nil && !w.ExpiresAt.After(v.ServerTime) {
					v.Status = "EXPIRED"
				} else {
					v.Status = "INVALIDATED"
				}
				if team != 0 {
					continue
				}
			} else if r.JoinMode == "DIRECT" {
				if err := db.Table("eligible_waiters").Where("recruitment_id=? AND status<>'RECONFIRM' AND (created_at,id)<=(?,?)", r.ID, w.CreatedAt, w.ID).Count(&v.Position).Error; err != nil {
					return nil, err
				}
			}
		}
		if team != 0 {
			if r.JoinMode == "DIRECT" {
				v.RoleID, v.Role, v.Skills, v.UserID = "", "", nil, 0
			} else {
				p, err := s.Account.Profile(db, w.UserID)
				if err != nil {
					return nil, err
				}
				v.Name = strings.TrimSpace(p.Nickname)
			}
		}
		out = append(out, v)
	}
	return out, nil
}
