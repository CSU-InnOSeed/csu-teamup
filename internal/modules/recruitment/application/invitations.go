package application

import (
	"context"
	"errors"
	"strconv"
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
	SourceID shared.ID `json:"source_id,string,omitempty"`
	RoleID   string    `json:"role_id"`
	UserID   shared.ID `json:"user_id,string"`
	Role     string    `json:"role"`
	Message  string    `json:"message"`
	Version  int       `json:"version"`
}

type InviteOption struct {
	Terms         *AdmissionReview `json:"terms,omitempty"`
	WaitID        shared.ID        `json:"wait_id,string,omitempty"`
	Team          *TeamSummary     `json:"team"`
	ExpiresAt     time.Time        `json:"expires_at"`
	ApplicationID shared.ID        `json:"application_id,string,omitempty"`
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

func inviteSource(db *gorm.DB, viewer, peer, source shared.ID) (bool, error) {
	if source == 0 {
		return visibleCard(db, viewer, peer)
	}
	var ok bool
	err := db.Raw("SELECT EXISTS(SELECT 1 FROM visible_seekers WHERE viewer_id=? AND user_id=? AND source_id=?)", viewer, peer, source).Scan(&ok).Error
	return ok, err
}

func (s *Service) InviteOptions(ctx context.Context, user, peer, source shared.ID) ([]InviteOption, error) {
	db := s.DB.WithContext(ctx)
	ok, err := inviteSource(db, user, peer, source)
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
		if r.Seeking || source != 0 && r.Category != "COMPETITION" {
			continue
		}
		v, err := s.invitationOption(db, r, peer)
		if err != nil {
			var business *shared.Error
			if errors.As(err, &business) && business.Status < 500 {
				continue
			}
			return nil, err
		}
		if v.ApplicationID == 0 && v.WaitID == 0 {
			v.Terms, err = s.admissionReview(db, r, 0, 0, r.TermsVersion)
			if err != nil {
				return nil, err
			}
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
	if r.Seeking || in.SourceID != 0 && r.Category != "COMPETITION" {
		return x, shared.ErrInvalid
	}
	ok, err := inviteSource(tx, user, in.UserID, in.SourceID)
	if err != nil {
		return x, err
	}
	if !ok {
		return x, shared.ErrMissing
	}
	in.Role, in.Message = strings.TrimSpace(in.Role), strings.TrimSpace(in.Message)
	if len(r.RolePlan) > 0 {
		if err := loadRoles(tx, &r); err != nil {
			return x, err
		}
		name, err := roleSeat(r, in.RoleID, false)
		if err != nil {
			return x, err
		}
		in.Role = name
	} else if in.RoleID != "" {
		return x, shared.ErrInvalid
	}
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
	x = domain.Invitation{ID: s.ID(), OwnerID: user, UserID: in.UserID, RecruitmentID: id, Role: in.Role, Message: in.Message, Status: "PENDING", ExpiresAt: option.ExpiresAt, CreatedAt: shared.Now(), TermsVersion: r.TermsVersion}
	x.SourceID = in.SourceID
	x.RoleID = in.RoleID
	if err := tx.Create(&x).Error; err != nil {
		return x, err
	}
	if err := s.Notification.Notify(tx, in.UserID, "INVITATION_PENDING", x.ID, id); err != nil {
		return x, err
	}
	return x, s.Notification.Notify(tx, x.OwnerID, "INVITATION_SENT", x.ID, id)
}

type InvitationView struct {
	UnreadIDs []string `json:"unread_ids,omitempty"`
	domain.Invitation
	ServerTime time.Time        `json:"server_time"`
	Terms      *AdmissionReview `json:"terms,omitempty"`
	CanWait    bool             `json:"can_wait"`
	Next       *PublicSession   `json:"next,omitempty"`
	CanContact bool             `json:"can_contact"`
	Team       *TeamSummary     `json:"team,omitempty"`
	Peer       string           `json:"peer,omitempty"`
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
	// Link only this viewer's unread invitation events, including later replies.
	ids := make([]shared.ID, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	unread := make(map[shared.ID][]string)
	if len(ids) > 0 {
		var events []notify.Notification
		if err := db.Select("id", "reference").Where("user_id = ? AND read_at IS NULL AND reference IN ? AND type LIKE 'INVITATION!_%' ESCAPE '!'", user, ids).Find(&events).Error; err != nil {
			return nil, err
		}
		for _, event := range events {
			unread[event.Reference] = append(unread[event.Reference], strconv.FormatInt(int64(event.ID), 10))
		}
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
		v := InvitationView{Invitation: x, ServerTime: shared.Now(), UnreadIDs: unread[x.ID]}
		peer := x.OwnerID
		if sent {
			peer = x.UserID
		}
		blocked, err := chatstore.Blocked(db, user, peer)
		if err != nil {
			return nil, err
		}
		r, membership, err := s.Readable(db, user, x.RecruitmentID)
		if err != nil && !errors.Is(err, shared.ErrMissing) {
			return nil, err
		}
		// A withdrawal, transfer or hidden card also revokes the historical
		// summary. Acceptance uses the student's current membership instead.
		allowed := err == nil && !blocked && x.OwnerID == r.OwnerID && r.ActivityStatus == "ACTIVE" && x.Status != "INVALIDATED" && x.Status != "WITHDRAWN"
		if allowed && x.Status != "PENDING" {
			if !sent && x.Status == "ACCEPTED" {
				allowed = membership.ID != 0
			} else {
				allowed, err = inviteSource(db, x.OwnerID, x.UserID, x.SourceID)
				if err != nil {
					return nil, err
				}
			}
		}
		if allowed {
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
			switch {
			case x.Status == "PENDING":
				var reviewer shared.ID
				if !sent {
					reviewer = user
				}
				// Keep decline available if a particular arrangement or conflict
				// cannot be read. Admission still requires a fresh review below.
				v.Terms, err = s.admissionReview(db, r, reviewer, x.ID, x.TermsVersion)
				if err != nil {
					v.Terms = nil
				}
			case !sent && x.Status == "FULL":
				var cap Capabilities
				if err := s.waitCapabilities(db, r, user, state, &cap); err != nil {
					return nil, err
				}
				v.CanWait = cap.CanWait
			case !sent && x.Status == "ACCEPTED":
				arr, err := arrangement(db, r)
				if err != nil {
					return nil, err
				}
				if len(arr.Sessions) > 0 {
					v.Next = &arr.Sessions[0]
				}
				i, err := s.Campus.Identity(db, user)
				if err != nil {
					return nil, err
				}
				v.CanContact = i.Valid(shared.Now())
			}
		} else {
			v.Role, v.Message = "", ""
			if v.Status == "PENDING" {
				v.Status = "INVALIDATED"
			}
		}
		out = append(out, v)
	}
	return out, nil
}

// Serialize a student's invitation and role confirmations before locking a
// team. Conflict checks then see the last committed membership. Negative keys
// are separate from the positive migration/identity locks. Locking a user row
// would block foreign-key checks in transactions that already hold a team.
func lockStudentConfirmation(tx *gorm.DB, user shared.ID) error {
	return tx.Exec("SELECT pg_advisory_xact_lock(?)", -int64(user)).Error
}

func (c Commands) DecideInvitation(user, id shared.ID, action string, in AdmissionConsent) (domain.Invitation, error) {
	s, tx := c.service, c.tx
	var x domain.Invitation
	var r domain.Recruitment
	if action == "accept" {
		if err := lockStudentConfirmation(tx, user); err != nil {
			return x, err
		}
	}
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
		if in.RoleID != "" && in.RoleID != x.RoleID {
			return x, shared.Problem(409, "role_changed")
		}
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
		review, err := s.admissionReview(tx, r, user, id, x.TermsVersion)
		if err != nil {
			return x, err
		}
		if err := review.verify(in, true); err != nil {
			return x, err
		}
		now = shared.Now()
		if !now.Before(x.ExpiresAt) || !now.Before(r.Deadline) {
			return finish("INVALIDATED", "", 0)
		}
		if err := s.addMember(tx, r, user, now, x.RoleID, false); err != nil {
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
	case "ACTIVITY_START", "OCCURRENCE_CANCELLED", "OCCURRENCE_CHANGED", "OCCURRENCE_MOVED":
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
