package application

import (
	"errors"
	"time"

	chatstore "csu-teamup/internal/modules/chat/infrastructure"
	"csu-teamup/internal/modules/recruitment/domain"
	teamstore "csu-teamup/internal/modules/recruitment/infrastructure"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

// TeamSummary deliberately excludes contact information, precise location and member profiles.
type TeamSummary struct {
	RoleAvailability []domain.RoleAvailability `json:"role_availability,omitempty"`
	ContactMode      string                    `json:"contact_mode"`
	Reserved         int                       `json:"reserved_count"`
	ID               shared.ID                 `json:"id,string"`
	Title            string                    `json:"title"`
	School           string                    `json:"school_name"`
	LocationType     string                    `json:"location_type"`
	Deadline         time.Time                 `json:"deadline"`
	Confirmed        int                       `json:"confirmed_count"`
	Capacity         int                       `json:"capacity"`
	Remaining        int                       `json:"remaining_count"`
	Status           string                    `json:"status"`
	JoinMode         string                    `json:"join_mode"`
	Version          int                       `json:"version"`
}

func summary(r domain.Recruitment, state string) *TeamSummary {
	return &TeamSummary{RoleAvailability: r.RoleAvailability, ContactMode: r.ContactMode, Reserved: r.Reserved, ID: r.ID, Title: r.Title, School: r.SchoolName, LocationType: r.LocationType, Deadline: r.Deadline, Confirmed: r.MemberCount + r.ExternalCount, Capacity: r.Capacity, Remaining: r.Remaining(), Status: state, JoinMode: r.JoinMode, Version: r.Version}
}

func pending(a domain.Application, r domain.Recruitment, now time.Time) bool {
	return a.Status == "PENDING" && !a.Reconfirm && r.ActivityStatus == "ACTIVE" && r.RecruitStatus != "CLOSED" && r.ModerationStatus == "NORMAL" && now.Before(r.Deadline)
}

func nudgeAllowed(a domain.Application, state string, blocked bool, now time.Time) bool {
	return a.Status == "PENDING" && !a.Reconfirm && a.NudgedAt == nil && state == "OPEN" && !blocked && !now.Before(a.CreatedAt.Add(24*time.Hour))
}

func (s *Service) applicationOptions(tx *gorm.DB, viewer shared.ID, owner bool, r domain.Recruitment, v *ApplicationView) error {
	a := v.Application
	now := shared.Now()
	if owner {
		v.HeldForReview = a.Held && a.Status == "PENDING"
	} else {
		if _, _, err := s.Readable(tx, viewer, r.ID); err != nil {
			if !errors.Is(err, shared.ErrMissing) {
				return err
			}
			v.RecruitmentStatus = ""
			v.CurrentMember = false
			return nil
		}
	}
	v.Team = summary(r, v.RecruitmentStatus)
	offer, err := s.roleOffer(tx, r, viewer, a.UserID, a.ID, 0)
	if err != nil {
		return err
	}
	v.RoleOffer = offer
	if offer != nil && offer.Status == "PENDING" {
		v.Status = "ROLE_OFFER"
		return nil
	}
	if a.Status == "RECONFIRM" && !owner {
		terms, err := s.admissionReview(tx, r, viewer, a.ID, a.TermsVersion)
		if err != nil {
			return err
		}
		v.Terms = terms
	}
	if pending(a, r, now) {
		blocked, err := chatstore.Blocked(tx, a.UserID, r.OwnerID)
		if err != nil {
			return err
		}
		v.CanChat = !blocked
		if !blocked && v.RecruitmentStatus == "FULL" {
			var cap Capabilities
			if err := s.waitCapabilities(tx, r, a.UserID, "FULL", &cap); err != nil {
				return err
			}
			i, err := s.Campus.Identity(tx, a.UserID)
			if err != nil {
				return err
			}
			v.CanWait = cap.CanWait && cap.ConvertID == a.ID && i.Valid(now) && scopeAllows(r, i, now)
		}
		v.CanNudge = !owner && nudgeAllowed(a, v.RecruitmentStatus, blocked, now)
	}
	if !owner && !v.CurrentMember && a.Status == "INVALIDATED" && v.RecruitmentStatus == "OPEN" && r.JoinMode == "APPLICATION" {
		if err := s.eligibility(tx, r, viewer); err != nil {
			var business *shared.Error
			if errors.As(err, &business) && business.Status < 500 {
				return nil
			}
			return err
		}
		if err := tx.Raw(`SELECT count(*) FILTER (WHERE created_at>?)<3 AND
 count(*) FILTER (WHERE created_at>? OR status IN ('REJECTED','PENDING'))=0 AS allowed
 FROM applications WHERE recruitment_id=? AND user_id=?`, now.Add(-24*time.Hour), now.Add(-time.Minute), r.ID, viewer).Scan(&v.CanReapply).Error; err != nil {
			return err
		}
	}
	return nil
}

func lockApplication(tx *gorm.DB, id shared.ID) (domain.Application, domain.Recruitment, error) {
	var a domain.Application
	var r domain.Recruitment
	if err := tx.Select("recruitment_id").Take(&a, "id=?", id).Error; err != nil {
		return a, r, storage.Missing(err)
	}
	if err := storage.Lock(tx, &r, a.RecruitmentID); err != nil {
		return a, r, err
	}
	err := storage.Lock(tx, &a, id)
	return a, r, err
}

func (c Commands) MarkApplication(user, id shared.ID, action string) error {
	tx, s := c.tx, c.service
	a, r, err := lockApplication(tx, id)
	if err != nil {
		return err
	}
	now := shared.Now()
	if action == "nudge" {
		if user != a.UserID {
			return shared.ErrMissing
		}
		if a.NudgedAt != nil {
			return nil
		}
		if a.Flexible {
			if active, err := hasRoleOffer(tx, id); err != nil {
				return err
			} else if active {
				return shared.Problem(409, "role_offer_pending")
			}
		}
		if err = s.eligibility(tx, r, user); err != nil {
			return err
		}
		state, err := s.effectiveState(tx, &r, now)
		if err != nil {
			return err
		}
		blocked, err := chatstore.Blocked(tx, user, r.OwnerID)
		if err != nil {
			return err
		}
		if !nudgeAllowed(a, state, blocked, now) {
			return shared.Problem(409, "nudge_unavailable")
		}
		if err := tx.Model(&a).Update("nudged_at", now).Error; err != nil {
			return err
		}
		return s.Notification.Notify(tx, r.OwnerID, "APPLICATION_NUDGE", a.ID, r.ID)
	}
	if user != r.OwnerID {
		return shared.ErrMissing
	}
	if _, err := s.Campus.RequireCampus(tx, user); err != nil {
		return err
	}
	if !pending(a, r, now) {
		return shared.ErrState
	}
	return tx.Model(&a).Update("held", action == "hold").Error
}

// ApplicantForChat verifies the current captain in the same transaction as
// thread creation. Accepted applications qualify only while the student is a member.
func (s *Service) ApplicantForChat(tx *gorm.DB, user, id shared.ID) (shared.ID, shared.ID, error) {
	a, r, err := lockApplication(tx, id)
	if err != nil {
		return 0, 0, err
	}
	if user != r.OwnerID || r.ModerationStatus != "NORMAL" || r.ActivityStatus != "ACTIVE" {
		return 0, 0, shared.ErrMissing
	}
	if _, err := s.Campus.RequireCampus(tx, user); err != nil {
		return 0, 0, err
	}
	if a.Status == "ACCEPTED" {
		m, err := teamstore.CurrentMembership(tx, a.UserID, r.ID)
		if err != nil {
			return 0, 0, err
		}
		if m.ID == 0 {
			return 0, 0, shared.ErrState
		}
	} else if !pending(a, r, shared.Now()) {
		return 0, 0, shared.ErrState
	}
	return r.ID, a.UserID, nil
}

func (s *Service) transferApplications(tx *gorm.DB, id, owner shared.ID) error {
	if err := closeRoleOffers(tx, id, "INVALIDATED", "owner_id<>?", owner); err != nil {
		return err
	}
	if err := expireInvites(tx, "recruitment_id=?", id); err != nil {
		return err
	}
	var pendingIDs []shared.ID
	q := tx.Model(&domain.Application{}).Where("recruitment_id=? AND status='PENDING' AND NOT reconfirm", id)
	if err := q.Pluck("id", &pendingIDs).Error; err != nil {
		return err
	}
	if err := tx.Model(&domain.Application{}).Where("recruitment_id=? AND status='PENDING'", id).Update("held", false).Error; err != nil {
		return err
	}
	for _, ref := range pendingIDs {
		if err := s.Notification.Notify(tx, owner, "APPLICATION_PENDING", ref, id); err != nil {
			return err
		}
	}
	return nil
}
