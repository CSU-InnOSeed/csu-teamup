package application

import (
	"context"
	"errors"
	"strings"
	"time"

	chatstore "csu-teamup/internal/modules/chat/infrastructure"
	notify "csu-teamup/internal/modules/notification/domain"
	"csu-teamup/internal/modules/recruitment/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

type InviteInput struct {
	UserID  shared.ID `json:"user_id,string"`
	Role    string    `json:"role"`
	Message string    `json:"message"`
	Version int       `json:"version"`
}

type InviteOption struct {
	WaitID        shared.ID    `json:"wait_id,string,omitempty"`
	Team          *TeamSummary `json:"team"`
	ExpiresAt     time.Time    `json:"expires_at"`
	ApplicationID shared.ID    `json:"application_id,string,omitempty"`
}

func expireInvites(tx *gorm.DB, where string, args ...any) error {
	return tx.Model(&domain.Invitation{}).Where("status='PENDING'").Where(where, args...).Updates(map[string]any{"status": "INVALIDATED", "decided_at": shared.Now()}).Error
}

func pendingInvite(tx *gorm.DB, team, user shared.ID) (shared.ID, error) {
	var id shared.ID
	if user == 0 {
		return 0, nil
	}
	err := tx.Table("active_invitations").Select("id").Where("recruitment_id=? AND user_id=?", team, user).Scan(&id).Error
	return id, err
}

func (s *Service) invitationOption(tx *gorm.DB, r domain.Recruitment, peer shared.ID) (InviteOption, error) {
	var option InviteOption
	if err := s.eligibility(tx, r, peer); err != nil {
		return option, err
	}
	if entry, err := waitingFor(tx, r.ID, peer); err != nil {
		return option, err
	} else if entry != 0 {
		state, err := s.effectiveState(tx, &r, shared.Now())
		option.WaitID = entry
		option.Team = summary(r, state)
		return option, err
	}
	if err := s.joinable(tx, &r); err != nil {
		return option, err
	}
	var barred bool
	if err := tx.Raw(`SELECT EXISTS(SELECT 1 FROM memberships WHERE user_id=? AND recruitment_id=? AND left_at IS NULL)
 OR EXISTS(SELECT 1 FROM applications WHERE user_id=? AND recruitment_id=? AND status='REJECTED')
 OR EXISTS(SELECT 1 FROM invitations WHERE user_id=? AND recruitment_id=? AND status='DECLINED' AND decided_at>?)`, peer, r.ID, peer, r.ID, peer, r.ID, shared.Now().Add(-7*24*time.Hour)).Scan(&barred).Error; err != nil {
		return option, err
	}
	if barred {
		return option, shared.Problem(409, "invite_unavailable")
	}
	if id, err := pendingInvite(tx, r.ID, peer); err != nil {
		return option, err
	} else if id != 0 {
		return option, shared.Problem(409, "invitation_pending")
	}
	err := tx.Model(&domain.Application{}).Select("id").Where("recruitment_id=? AND user_id=? AND status='PENDING'", r.ID, peer).Scan(&option.ApplicationID).Error
	if err != nil {
		return option, err
	}
	option.Team = summary(r, "OPEN")
	option.ExpiresAt = inviteExpiry(r.Deadline, shared.Now())
	return option, nil
}

func (s *Service) InviteOptions(ctx context.Context, user, peer shared.ID) ([]InviteOption, error) {
	db := s.DB.WithContext(ctx)
	ok, err := visibleCard(db, user, peer)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, shared.ErrMissing
	}
	var rows []domain.Recruitment
	if err := db.Where("owner_id=? AND moderation_status='NORMAL' AND activity_status='ACTIVE' AND recruit_status='OPEN' AND deadline>?", user, shared.Now()).Order("id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]InviteOption, 0, len(rows))
	for _, r := range rows {
		v, err := s.invitationOption(db, r, peer)
		if err != nil {
			var business *shared.Error
			if errors.As(err, &business) && business.Status < 500 {
				continue
			}
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

func (c Commands) Invite(user, id shared.ID, in InviteInput) (domain.Invitation, error) {
	s, tx := c.service, c.tx
	var r domain.Recruitment
	var x domain.Invitation
	if err := storage.Lock(tx, &r, id); err != nil {
		return x, err
	}
	if r.OwnerID != user {
		return x, shared.ErrMissing
	}
	if r.Version != in.Version {
		return x, shared.ErrVersion
	}
	ok, err := visibleCard(tx, user, in.UserID)
	if err != nil {
		return x, err
	}
	if !ok {
		return x, shared.ErrMissing
	}
	in.Role, in.Message = strings.TrimSpace(in.Role), strings.TrimSpace(in.Message)
	if !shared.ValidLength(in.Role, 1, 30) || !shared.ValidLength(in.Message, 0, 200) {
		return x, shared.ErrInvalid
	}
	if err := expireInvites(tx, "recruitment_id=? AND user_id=? AND NOT EXISTS(SELECT 1 FROM active_invitations a WHERE a.id=invitations.id)", id, in.UserID); err != nil {
		return x, err
	}
	option, err := s.invitationOption(tx, r, in.UserID)
	if err != nil {
		return x, err
	}
	if option.WaitID != 0 {
		return x, shared.Problem(409, "already_waiting")
	}
	if option.ApplicationID != 0 {
		return x, shared.Problem(409, "application_pending")
	}
	x = domain.Invitation{ID: s.ID(), OwnerID: user, UserID: in.UserID, RecruitmentID: id, Role: in.Role, Message: in.Message, Status: "PENDING", ExpiresAt: option.ExpiresAt, CreatedAt: shared.Now()}
	if err := tx.Create(&x).Error; err != nil {
		return x, err
	}
	return x, s.Notification.Notify(tx, in.UserID, "INVITATION_PENDING", x.ID, id)
}

type InvitationView struct {
	domain.Invitation
	Team *TeamSummary `json:"team,omitempty"`
	Peer string       `json:"peer,omitempty"`
}

func (s *Service) Invitations(ctx context.Context, user shared.ID, sent bool, focus shared.ID, limit, offset int) ([]InvitationView, error) {
	db := s.DB.WithContext(ctx)
	q := db.Model(&domain.Invitation{})
	if sent {
		q = q.Where("owner_id=?", user)
	} else {
		q = q.Where("user_id=?", user)
	}
	if focus != 0 {
		q = q.Where("id=?", focus)
		offset = 0
	}
	var rows []domain.Invitation
	if err := q.Order("id DESC").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]InvitationView, 0, len(rows))
	for _, x := range rows {
		if x.Status == "PENDING" {
			id, err := pendingInvite(db, x.RecruitmentID, x.UserID)
			if err != nil {
				return nil, err
			}
			if id != x.ID {
				x.Status = "INVALIDATED"
			}
		}
		v := InvitationView{Invitation: x}
		peer := x.OwnerID
		if sent {
			peer = x.UserID
		}
		blocked, err := chatstore.Blocked(db, user, peer)
		if err != nil {
			return nil, err
		}
		r, _, err := s.Readable(db, user, x.RecruitmentID)
		if err != nil && !errors.Is(err, shared.ErrMissing) {
			return nil, err
		}
		if err == nil && !blocked && x.Status != "INVALIDATED" {
			state, err := s.effectiveState(db, &r, shared.Now())
			if err != nil {
				return nil, err
			}
			v.Team = summary(r, state)
			p, err := s.Account.Profile(db, peer)
			if err != nil {
				return nil, err
			}
			v.Peer = p.Nickname
		} else {
			v.Role, v.Message = "", ""
		}
		out = append(out, v)
	}
	return out, nil
}

func (c Commands) DecideInvitation(user, id shared.ID, action string, confirmConflict bool) (domain.Invitation, error) {
	s, tx := c.service, c.tx
	var x domain.Invitation
	var r domain.Recruitment
	if err := tx.Select("recruitment_id").Take(&x, "id=?", id).Error; err != nil {
		return x, storage.Missing(err)
	}
	if err := storage.Lock(tx, &r, x.RecruitmentID); err != nil {
		return x, err
	}
	if err := storage.Lock(tx, &x, id); err != nil {
		return x, err
	}
	if (action == "withdraw" && user != x.OwnerID) || (action != "withdraw" && user != x.UserID) {
		return domain.Invitation{}, shared.ErrMissing
	}
	if x.Status != "PENDING" {
		x.Role, x.Message = "", ""
		return x, nil
	}
	now := shared.Now()
	finish := func(status, kind string, recipient shared.ID) (domain.Invitation, error) {
		x.Status, x.DecidedAt = status, &now
		if err := tx.Save(&x).Error; err != nil {
			return x, err
		}
		if kind != "" {
			if err := s.Notification.Notify(tx, recipient, kind, id, r.ID); err != nil {
				return x, err
			}
		}
		x.Role, x.Message = "", ""
		return x, nil
	}
	current, err := pendingInvite(tx, r.ID, x.UserID)
	if err != nil {
		return x, err
	}
	if current != x.ID {
		return finish("INVALIDATED", "", 0)
	}
	switch action {
	case "withdraw":
		return finish("WITHDRAWN", "INVITATION_WITHDRAWN", x.UserID)
	case "decline":
		return finish("DECLINED", "INVITATION_DECLINED", x.OwnerID)
	case "accept":
		if err := s.eligibility(tx, r, user); err != nil {
			return x, err
		}
		if err := s.syncQueue(tx, r, ""); err != nil {
			return x, err
		}
		if err := s.joinable(tx, &r); errors.Is(err, shared.ErrFull) {
			return finish("FULL", "INVITATION_FULL", x.OwnerID)
		} else if err != nil {
			return x, err
		}
		if err := acknowledgeOverlap(tx, user, r.ID, confirmConflict); err != nil {
			return x, err
		}
		if err := s.addMember(tx, r, user, now); err != nil {
			return x, err
		}
		if err := s.Notification.Notify(tx, user, "INVITATION_JOINED", id, r.ID); err != nil {
			return x, err
		}
		return finish("ACCEPTED", "INVITATION_ACCEPTED", x.OwnerID)
	default:
		return x, shared.ErrInvalid
	}
}

func (s *Service) EligibleMail(tx *gorm.DB, j notify.MailTask, now time.Time) (bool, error) {
	switch j.Kind {
	case "ACTIVITY_START", "OCCURRENCE_CANCELLED", "OCCURRENCE_CHANGED":
		return s.calendarMail(tx, j, now)
	case "FAVORITE_LOW", "FAVORITE_OPEN", "FAVORITE_DEADLINE":
		return s.validFavoriteMail(tx, j, now)
	case "SUBSCRIPTION_MATCH":
		return s.validMatch(tx, j.UserID, j.RecruitmentID, now)
	case "WAITLIST_OFFER":
		var valid bool
		err := tx.Raw("SELECT EXISTS (SELECT 1 FROM wait_tasks WHERE kind='WAITLIST_OFFER' AND user_id=? AND reference=?)", j.UserID, j.Reference).Scan(&valid).Error
		return valid, err
	case "INVITATION_PENDING":
		id, err := pendingInvite(tx, j.RecruitmentID, j.UserID)
		if err != nil || id != j.Reference {
			return false, err
		}
		var r domain.Recruitment
		if err := tx.Take(&r, "id=?", j.RecruitmentID).Error; err != nil {
			return false, err
		}
		state, err := s.effectiveState(tx, &r, now)
		return state == "OPEN", err
	}
	return true, nil
}
