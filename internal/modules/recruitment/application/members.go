package application

import (
	"context"
	teamstore "csu-teamup/internal/modules/recruitment/infrastructure"
	"errors"
	"strings"
	"time"

	accountdomain "csu-teamup/internal/modules/account/domain"
	"csu-teamup/internal/modules/recruitment/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

type JoinInput struct {
	RoleID          string `json:"role_id"`
	Flexible        bool   `json:"flexible"`
	ConfirmConflict bool   `json:"confirm_conflict"`
	IntendedRole    string `json:"intended_role"`
	Version         int    `json:"version"`
	Message         string `json:"message"`
}

func (s *Service) eligibility(tx *gorm.DB, r domain.Recruitment, user shared.ID) error {
	if r.Seeking {
		return shared.ErrState
	}
	if err := s.Account.RequireActive(tx, user); err != nil {
		return err
	}
	i, err := s.Campus.Identity(tx, user)
	if err != nil {
		return err
	}
	t := shared.Now()
	if !scopeAllows(r, i, t) {
		return shared.ErrMissing
	}
	if !i.Valid(t) {
		return shared.ErrCampus
	}
	return s.notRemoved(tx, r.ID, user)
}

func (s *Service) notRemoved(tx *gorm.DB, recruit, user shared.ID) error {
	var restricted int64
	if err := tx.Model(&domain.Membership{}).Where("recruitment_id=? AND user_id=? AND removed", recruit, user).Count(&restricted).Error; err != nil {
		return err
	}
	if restricted > 0 {
		return shared.Problem(403, "member_removed")
	}
	return nil
}

func (s *Service) joinable(tx *gorm.DB, r *domain.Recruitment) error {
	state, err := s.effectiveState(tx, r, shared.Now())
	if err != nil {
		return err
	}
	switch state {
	case "OPEN":
		return nil
	case "FULL":
		return shared.ErrFull
	case "HIDDEN":
		return shared.ErrMissing
	default:
		return shared.Problem(409, "recruitment_"+strings.ToLower(state))
	}
}

func (c Commands) Join(user, id shared.ID, in JoinInput, direct bool) (domain.Application, error) {
	s, tx := c.service, c.tx
	var r domain.Recruitment
	var a domain.Application
	if err := storage.Lock(tx, &r, id); err != nil {
		return a, err
	}
	if r.ModerationStatus != "NORMAL" {
		return a, shared.ErrMissing
	}
	method := "APPLICATION"
	if direct {
		method = "DIRECT"
	}
	if err := s.eligibility(tx, r, user); err != nil {
		return a, err
	}
	if r.JoinMode != method {
		return a, shared.ErrState
	}
	m, err := teamstore.CurrentMembership(tx, user, id)
	if err != nil {
		return a, err
	}
	if m.ID != 0 {
		if !direct || m.Role == "OWNER" {
			return a, shared.ErrState
		}
		err := tx.Where("recruitment_id=? AND user_id=? AND method='DIRECT' AND status='ACCEPTED'", id, user).Order("id DESC").Take(&a).Error
		return a, storage.Missing(err)
	}
	if pending, err := pendingInvite(tx, id, user); err != nil {
		return a, err
	} else if pending != 0 {
		return a, shared.Problem(409, "invitation_pending")
	}
	if err := s.syncQueue(tx, r, ""); err != nil {
		return a, err
	}
	if entry, err := waitingFor(tx, id, user); err != nil {
		return a, err
	} else if entry != 0 {
		return a, shared.Problem(409, "already_waiting")
	}
	if !direct {
		err := tx.Take(&a, "recruitment_id=? AND user_id=? AND status='PENDING'", id, user).Error
		if err == nil {
			if !shared.Now().Before(r.Deadline) {
				return s.finishApplication(tx, a, "INVALIDATED", "deadline_passed")
			}
			return a, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return a, err
		}
	}
	if err := s.joinable(tx, &r); err != nil {
		if direct && err == shared.ErrFull {
			return a, errQueuePriority
		}
		return a, err
	}
	if in.Version != r.Version {
		return a, shared.ErrVersion
	}
	if err := acknowledgeOverlap(tx, user, id, in.ConfirmConflict); err != nil {
		return a, err
	}
	minimum := 1
	if direct {
		minimum = 0
	}
	in.Message = strings.TrimSpace(in.Message)
	in.IntendedRole = strings.TrimSpace(in.IntendedRole)
	if len(r.RolePlan) > 0 {
		name, err := roleSeat(r, in.RoleID, !direct && in.Flexible)
		if err != nil {
			return a, err
		}
		in.IntendedRole = name
	} else if in.RoleID != "" || in.Flexible {
		return a, shared.ErrInvalid
	}
	if direct && in.Flexible {
		return a, shared.ErrInvalid
	}
	if !shared.ValidLength(in.Message, minimum, 300) || !shared.ValidLength(in.IntendedRole, 0, 30) {
		return a, shared.ErrInvalid
	}
	var last domain.Application
	q := tx.Where("recruitment_id=? AND user_id=?", id, user)
	err = q.Order("attempt_no DESC").Take(&last).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return a, err
	}
	t := shared.Now()
	if !direct {
		var rejected int64
		if err := tx.Model(&domain.Application{}).Where("recruitment_id=? AND user_id=? AND status='REJECTED'", id, user).Count(&rejected).Error; err != nil {
			return a, err
		}
		if rejected > 0 {
			return a, shared.Problem(403, "application_rejected")
		}
		if wait := last.CreatedAt.Add(time.Minute).Sub(t); wait > 0 {
			return a, &shared.Error{Status: 429, Code: "application_rate_limited", Retry: int64(wait/time.Second) + 1}
		}
		var recent []domain.Application
		if err := tx.Where("recruitment_id=? AND user_id=? AND created_at>?", id, user, t.Add(-24*time.Hour)).Order("created_at").Limit(3).Find(&recent).Error; err != nil {
			return a, err
		}
		if len(recent) >= 3 {
			return a, &shared.Error{Status: 429, Code: "application_rate_limited", Retry: int64(recent[0].CreatedAt.Add(24*time.Hour).Sub(t)/time.Second) + 1}
		}
	}
	a = domain.Application{ID: s.ID(), RecruitmentID: id, UserID: user, AttemptNo: last.AttemptNo + 1, Message: in.Message,
		IntendedRole: in.IntendedRole, TermsVersion: r.TermsVersion, RoleID: in.RoleID, Flexible: in.Flexible,
		Status: "PENDING", RecruitmentVersion: r.Version, Method: method, CreatedAt: t}
	if direct {
		a.Status = "ACCEPTED"
		a.DecidedAt = &t
	}
	if err := tx.Create(&a).Error; err != nil {
		return a, err
	}
	if direct {
		if err := s.addMember(tx, r, user, t, a.RoleID, false); err != nil {
			return a, err
		}
		if err := s.Notification.Notify(tx, user, "JOINED", a.ID, id); err != nil {
			return a, err
		}
		return a, s.Notification.Notify(tx, r.OwnerID, "DIRECT_JOIN", a.ID, id)
	}
	if err := clearResume(tx, user, id); err != nil {
		return a, err
	}
	return a, s.Notification.Notify(tx, r.OwnerID, "APPLICATION_PENDING", a.ID, id)
}

func (s *Service) addMember(tx *gorm.DB, r domain.Recruitment, user shared.ID, t time.Time, roleID string, reserved bool) error {
	// A confirmed waiter consumes their own live hold, already deducted from
	// ordinary availability. All other admissions need a free seat now.
	if r.MemberCount+r.ExternalCount >= r.Capacity || !reserved && r.Remaining() <= 0 {
		return shared.ErrFull
	}
	if _, err := roleSeat(r, roleID, reserved); err != nil {
		return err
	}
	if reserved && len(r.RolePlan) > 0 {
		held := false
		for _, seat := range r.RoleAvailability {
			if seat.ID == roleID && seat.Offered > 0 && seat.Members+seat.ExternalCount+seat.Offered <= seat.Target {
				held = true
			}
		}
		if !held {
			return shared.Problem(409, "role_full")
		}
	}
	if err := tx.Model(&domain.Invitation{}).Where("user_id=? AND recruitment_id=? AND status='PENDING' AND id IN (SELECT id FROM active_invitations)", user, r.ID).Updates(map[string]any{"status": "ACCEPTED", "decided_at": t}).Error; err != nil {
		return err
	}
	if err := clearResume(tx, user, r.ID); err != nil {
		return err
	}
	m := domain.Membership{ID: s.ID(), RecruitmentID: r.ID, UserID: user, Role: "MEMBER", RoleID: roleID, JoinedAt: t}
	if err := tx.Create(&m).Error; err != nil {
		return err
	}
	r.MemberCount++
	if err := tx.Model(&r).Update("member_count", r.MemberCount).Error; err != nil {
		return err
	}
	return s.syncQueue(tx, r, "")
}

func (s *Service) applicationResult(tx *gorm.DB, a domain.Application, status, reason string) error {
	if a.Flexible && status != "ACCEPTED" {
		if err := closeRoleOffers(tx, a.RecruitmentID, "INVALIDATED", "application_id=?", a.ID); err != nil {
			return err
		}
	}
	if a.Reconfirm && status == "INVALIDATED" && reason == "deadline_passed" {
		reason = "unconfirmed_deadline"
	}
	if err := tx.Model(&a).Updates(map[string]any{"status": status, "reason": reason, "decided_at": shared.Now(), "held": false, "reconfirm": false}).Error; err != nil {
		return err
	}
	if status != "WITHDRAWN" {
		return s.Notification.Notify(tx, a.UserID, "APPLICATION_"+status, a.ID, a.RecruitmentID)
	}
	return nil
}

func (c Commands) DecideApplication(user, id shared.ID, action, reason string, version int) (domain.Application, error) {
	s, tx := c.service, c.tx
	var a domain.Application
	if err := tx.Take(&a, "id=?", id).Error; err != nil {
		return a, storage.Missing(err)
	}
	var r domain.Recruitment
	if err := storage.Lock(tx, &r, a.RecruitmentID); err != nil {
		return a, err
	}
	if err := storage.Lock(tx, &a, id); err != nil {
		return a, err
	}
	want := "WITHDRAWN"
	if action == "accept" {
		want = "ACCEPTED"
	}
	if action == "reject" {
		want = "REJECTED"
	}
	if (action == "withdraw" && user != a.UserID) || (action != "withdraw" && user != r.OwnerID) {
		return a, shared.ErrMissing
	}
	if a.Status == want {
		return a, nil
	}
	if a.Status != "PENDING" {
		return a, shared.ErrState
	}
	if !shared.Now().Before(r.Deadline) {
		return s.finishApplication(tx, a, "INVALIDATED", "deadline_passed")
	}
	if r.ModerationStatus != "NORMAL" || r.ActivityStatus != "ACTIVE" || r.RecruitStatus == "CLOSED" {
		return s.finishApplication(tx, a, "INVALIDATED", "recruitment_unavailable")
	}
	if action != "withdraw" && (a.Reconfirm || a.TermsVersion != r.TermsVersion || version != r.TermsVersion && (version != 0 || r.TermsVersion > 1)) {
		return a, shared.Problem(409, "application_review_changed")
	}
	if action != "withdraw" && a.Flexible {
		if active, err := hasRoleOffer(tx, id); err != nil {
			return a, err
		} else if active {
			return a, shared.Problem(409, "role_offer_pending")
		}
	}
	switch action {
	case "withdraw":
	case "reject":
		if _, err := s.Campus.RequireCampus(tx, user); err != nil {
			return a, err
		}
		if !shared.ValidLength(reason, 0, 100) {
			return a, shared.ErrInvalid
		}
	case "accept":
		if _, err := s.Campus.RequireCampus(tx, user); err != nil {
			return a, err
		}
		if err := s.eligibility(tx, r, a.UserID); err != nil {
			var business *shared.Error
			if errors.As(err, &business) && business.Status < 500 {
				return s.finishApplication(tx, a, "INVALIDATED", "eligibility_changed")
			}
			return a, err
		}
		if err := s.joinable(tx, &r); err != nil {
			return a, err
		}
		if err := s.addMember(tx, r, a.UserID, shared.Now(), a.RoleID, false); err != nil {
			return a, err
		}
		conflicts, err := scheduleConflicts(tx, a.UserID, r.ID)
		if err != nil {
			return a, err
		}
		if len(conflicts) > 0 {
			if err := s.Notification.Notify(tx, a.UserID, "SCHEDULE_CONFLICT", a.ID, r.ID); err != nil {
				return a, err
			}
		}
	default:
		return a, shared.ErrInvalid
	}
	return s.finishApplication(tx, a, want, reason)
}

func (s *Service) finishApplication(tx *gorm.DB, a domain.Application, status, reason string) (domain.Application, error) {
	if err := s.applicationResult(tx, a, status, reason); err != nil {
		return a, err
	}
	err := tx.Take(&a, "id=?", a.ID).Error
	return a, err
}

func (c Commands) Leave(actor, id, target shared.ID, reason string, removed bool) error {
	s, tx := c.service, c.tx
	var r domain.Recruitment
	if err := storage.Lock(tx, &r, id); err != nil {
		return err
	}
	if removed {
		if actor != r.OwnerID || r.ModerationStatus != "NORMAL" {
			return shared.ErrMissing
		}
		if _, err := s.Campus.RequireCampus(tx, actor); err != nil {
			return err
		}
	} else {
		if actor != target {
			return shared.ErrForbidden
		}
		member, err := teamstore.CurrentMembership(tx, actor, id)
		if err != nil {
			return err
		}
		if member.ID == 0 {
			return shared.ErrMissing
		}
	}
	if target == r.OwnerID || r.ActivityStatus != "ACTIVE" {
		return shared.ErrState
	}
	low := 0
	if removed {
		low = 1
	}
	if !shared.ValidLength(strings.TrimSpace(reason), low, 100) {
		return shared.ErrInvalid
	}
	return s.endMembership(tx, r, target, removed, reason)
}

func (s *Service) endMembership(tx *gorm.DB, r domain.Recruitment, user shared.ID, removed bool, reason string) error {
	if err := skipCalendarMail(tx.Where("user_id=? AND recruitment_id=?", user, r.ID)); err != nil {
		return err
	}
	m, err := teamstore.CurrentMembership(tx, user, r.ID)
	if err != nil {
		return err
	}
	if m.ID == 0 {
		return shared.ErrMissing
	}
	if err := tx.Model(&m).Updates(map[string]any{"left_at": shared.Now(), "exit_reason": reason, "removed": removed}).Error; err != nil {
		return err
	}
	r.MemberCount--
	if err := closeRoleOffers(tx, r.ID, "INVALIDATED", "membership_id=?", m.ID); err != nil {
		return err
	}
	if err := tx.Model(&r).Update("member_count", r.MemberCount).Error; err != nil {
		return err
	}
	if err := s.syncQueue(tx, r, ""); err != nil {
		return err
	}
	if err := tx.Model(&domain.Transfer{}).Where("recruitment_id=? AND to_user=? AND status='PENDING'", r.ID, user).Update("status", "INVALIDATED").Error; err != nil {
		return err
	}
	if removed {
		return s.Notification.Notify(tx, user, "MEMBER_REMOVED", m.ID, r.ID)
	}
	return s.Notification.Notify(tx, r.OwnerID, "MEMBER_LEFT", m.ID, r.ID)
}

type MemberView struct {
	RoleOffer *RoleOfferView `json:"role_offer,omitempty"`
	domain.Membership
	Profile accountdomain.Profile `json:"profile"`
}

func (s *Service) Members(ctx context.Context, user, id shared.ID) ([]MemberView, error) {
	db := s.DB.WithContext(ctx)
	r, m, err := s.Readable(db, user, id)
	if err != nil {
		return nil, err
	}
	if m.ID == 0 {
		return nil, shared.ErrMissing
	}
	var rows []domain.Membership
	if err := db.Where("recruitment_id=? AND left_at IS NULL", id).Order("joined_at").Find(&rows).Error; err != nil {
		return nil, err
	}
	result := make([]MemberView, 0, len(rows))
	for _, row := range rows {
		p, err := s.Account.Profile(db, row.UserID)
		if err != nil {
			return nil, err
		}
		offer, err := s.roleOffer(db, r, user, row.UserID, 0, row.ID)
		if err != nil {
			return nil, err
		}
		result = append(result, MemberView{Membership: row, Profile: p, RoleOffer: offer})
	}
	return result, nil
}

type ApplicationView struct {
	RoleOffer *RoleOfferView   `json:"role_offer,omitempty"`
	Terms     *AdmissionReview `json:"terms,omitempty"`
	CanWait   bool             `json:"can_wait"`
	domain.Application
	Team              *TeamSummary           `json:"team,omitempty"`
	HeldForReview     bool                   `json:"held,omitempty"`
	CanNudge          bool                   `json:"can_nudge"`
	CanReapply        bool                   `json:"can_reapply"`
	CanChat           bool                   `json:"can_chat"`
	Applicant         *accountdomain.Profile `json:"applicant,omitempty"`
	CurrentMember     bool                   `json:"current_member"`
	RecruitmentStatus string                 `json:"recruitment_status"`
}

type ApplicationFilter struct {
	Flexible           bool
	RoleID             string
	Status, Role, Sort string
	Held               bool
	Focus              shared.ID
}

func (s *Service) Applications(ctx context.Context, user, id shared.ID, filter ApplicationFilter, limit, offset int) ([]ApplicationView, error) {
	db := s.DB.WithContext(ctx)
	q := db.Model(&domain.Application{})
	status := filter.Status
	if id != 0 {
		var r domain.Recruitment
		if err := db.Take(&r, "id=? AND owner_id=? AND moderation_status='NORMAL'", id, user).Error; err != nil {
			return nil, storage.Missing(err)
		}
		q = q.Where("recruitment_id=?", id)
		if filter.Sort == "newest" {
			q = q.Order("created_at DESC,id DESC")
		} else {
			q = q.Order("created_at,id")
		}
		if filter.Role != "" {
			q = q.Where("strpos(lower(intended_role),lower(?))>0", strings.TrimSpace(filter.Role))
		}
		if filter.Flexible {
			q = q.Where("flexible")
		}
		if filter.RoleID != "" {
			q = q.Where("role_id=?", filter.RoleID)
		}
		if filter.Held {
			q = q.Where("held AND status='PENDING' AND EXISTS(SELECT 1 FROM recruitments r WHERE r.id=applications.recruitment_id AND r.deadline>?)", shared.Now())
		}
	} else {
		q = q.Where("user_id=?", user).Order("id DESC")
	}
	if filter.Focus != 0 {
		q = q.Where("id=?", filter.Focus)
		offset = 0
	}
	if status != "" {
		if status == "ROLE_OFFER" {
			q = q.Where("EXISTS(SELECT 1 FROM active_role_offers o WHERE o.application_id=applications.id)")
		} else if status == "PENDING" || status == "RECONFIRM" {
			if status == "PENDING" {
				q = q.Where("NOT EXISTS(SELECT 1 FROM active_role_offers o WHERE o.application_id=applications.id)")
			}
			q = q.Where("reconfirm=?", status == "RECONFIRM")
			q = q.Where("status='PENDING' AND EXISTS (SELECT 1 FROM recruitments r WHERE r.id=applications.recruitment_id AND r.deadline>? AND r.activity_status='ACTIVE' AND r.recruit_status<>'CLOSED' AND r.moderation_status='NORMAL')", shared.Now())
		} else if status == "INVALIDATED" {
			q = q.Where("status='INVALIDATED' OR (status='PENDING' AND EXISTS (SELECT 1 FROM recruitments r WHERE r.id=applications.recruitment_id AND r.deadline<=?))", shared.Now())
		} else {
			q = q.Where("status=?", status)
		}
	}
	var rows []domain.Application
	if err := q.Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]ApplicationView, 0, len(rows))
	for _, a := range rows {
		var r domain.Recruitment
		if err := db.Take(&r, "id=?", a.RecruitmentID).Error; err != nil {
			return nil, err
		}
		m, err := teamstore.CurrentMembership(db, a.UserID, a.RecruitmentID)
		if err != nil {
			return nil, err
		}
		state, err := s.effectiveState(db, &r, shared.Now())
		if err != nil {
			return nil, err
		}
		if a.Status == "PENDING" && !shared.Now().Before(r.Deadline) {
			a.Status = "INVALIDATED"
			a.Reason = "deadline_passed"
			if a.Reconfirm {
				a.Reason = "unconfirmed_deadline"
			}
		} else if a.Status == "PENDING" && a.Reconfirm {
			a.Status = "RECONFIRM"
		}
		v := ApplicationView{Application: a, CurrentMember: m.ID != 0, RecruitmentStatus: state}
		if err := s.applicationOptions(db, user, id != 0, r, &v); err != nil {
			return nil, err
		}
		if id != 0 {
			p, err := s.Account.Profile(db, a.UserID)
			if err != nil {
				return nil, err
			}
			v.Applicant = &p
		}
		out = append(out, v)
	}
	return out, nil
}
