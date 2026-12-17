package application

import (
	"encoding/json"
	"strings"
	"time"

	"csu-teamup/internal/modules/recruitment/domain"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

// AdmissionImpact is also embedded in a single-session change preview. The
// private fields only travel inside the transaction holding the team lock.
type AdmissionImpact struct {
	Token               string      `json:"token"`
	Critical            bool        `json:"critical"`
	Applications        int         `json:"applications"`
	Invitations         int         `json:"invitations"`
	Waiters             int         `json:"waiters"`
	Members             int         `json:"members"`
	RemovedApplications int         `json:"removed_applications"`
	RemovedInvitations  int         `json:"removed_invitations"`
	RemovedWaiters      int         `json:"removed_waiters"`
	Minimum             int         `json:"minimum"`
	Priority            int         `json:"priority"`
	Available           int         `json:"available"`
	Delta               int         `json:"delta"`
	Before              *editFields `json:"before,omitempty"`
	After               *editFields `json:"after,omitempty"`
	previous            Arrangement
	rows                []admissionRow
}

type editFields struct {
	domain.RecruitmentFields
	JoinMode string `json:"join_mode"`
}

type admissionRow struct {
	RoleID    string
	Proposed  string
	Unchanged bool
	ID        shared.ID
	UserID    shared.ID
	Kind      string
	Status    string
	Version   int
	Eligible  bool
}

// active_invitations and eligible_waiters already exclude blocked pairs.
// Blocking limits chat and nudges, but does not disqualify an application.
// Test the new scope separately so previously inaccessible links stay closed.
func (s *Service) admissionImpact(tx *gorm.DB, r domain.Recruitment, next domain.RecruitmentFields, critical bool) (AdmissionImpact, error) {
	impact := AdmissionImpact{Critical: critical, Minimum: r.MemberCount + next.ExternalCount}
	now := shared.Now()
	err := tx.Raw(`WITH candidates AS (
 SELECT 'application' kind,id,user_id,CASE WHEN reconfirm THEN 'RECONFIRM' ELSE 'PENDING' END status,terms_version version,role_id,
 CASE WHEN flexible THEN (SELECT o.to_id FROM active_role_offers o WHERE o.application_id=applications.id) END proposed
 FROM applications WHERE recruitment_id=? AND status='PENDING'
 UNION ALL
 SELECT 'invitation',x.id,x.user_id,x.status,x.terms_version,x.role_id,'' FROM invitations x
 WHERE x.recruitment_id=? AND x.id IN (SELECT id FROM active_invitations WHERE recruitment_id=?)
 UNION ALL
 SELECT 'wait',w.id,w.user_id,w.status,w.version,w.role_id,w.proposed_id FROM wait_entries w
 WHERE w.recruitment_id=? AND w.id IN (SELECT id FROM eligible_waiters WHERE recruitment_id=?)
 )
 SELECT c.*, i.user_id IS NOT NULL
 AND (?='PUBLIC' OR (?='SCHOOL' AND i.school_id=?) OR (?='CITY' AND i.city_id=?))
 AND NOT EXISTS (SELECT 1 FROM memberships m WHERE m.recruitment_id=? AND m.user_id=c.user_id AND (m.removed OR m.left_at IS NULL)) eligible
 FROM candidates c LEFT JOIN active_students i ON i.user_id=c.user_id
 UNION ALL
 SELECT 'member',id,user_id,role,0,role_id,'',true FROM memberships WHERE recruitment_id=? AND left_at IS NULL AND user_id<>?
 ORDER BY kind,id`, r.ID, r.ID, r.ID, r.ID, r.ID, next.Visibility, next.Visibility, r.SchoolID, next.Visibility, r.CityID, r.ID, r.ID, r.OwnerID).Scan(&impact.rows).Error
	if err != nil {
		return impact, err
	}
	roleOnly := critical && changedTerms(r, next) == "岗位分工"
	offered, waiting, retained := 0, 0, 0
	for i := range impact.rows {
		row := &impact.rows[i]
		if row.Kind == "wait" && row.Eligible && row.Status == "OFFERED" {
			offered++
		}
		if roleOnly && row.Eligible && row.Kind != "member" && !roleChanged(r.RecruitmentFields, next, row.RoleID) &&
			(row.Proposed == "" || !roleChanged(r.RecruitmentFields, next, row.Proposed)) {
			row.Unchanged = true
			if row.Kind == "wait" && row.Status == "OFFERED" {
				retained++
			}
			continue
		}
		switch row.Kind {
		case "application":
			if !now.Before(r.Deadline) {
				continue
			}
			if row.Eligible {
				impact.Applications++
			} else {
				impact.RemovedApplications++
			}
		case "invitation":
			if row.Eligible {
				impact.Invitations++
			} else {
				impact.RemovedInvitations++
			}
		case "wait":
			if !row.Eligible {
				impact.RemovedWaiters++
				continue
			}
			impact.Waiters++
			if row.Status == "WAITING" {
				waiting++
			}
		case "member":
			impact.Members++
		}
	}
	impact.Minimum = max(2, impact.Minimum+offered)
	impact.Delta = next.Capacity - next.ExternalCount - r.Capacity + r.ExternalCount
	empty := max(0, next.Capacity-r.MemberCount-next.ExternalCount-retained)
	if !critical {
		empty -= offered
	}
	if r.JoinMode == "DIRECT" && r.RecruitStatus == "OPEN" && (!critical || roleOnly) {
		if len(next.RolePlan) > 0 {
			waiting = matchedWaiters(next, impact.rows, critical)
		}
		impact.Priority = min(max(0, empty), waiting)
		empty -= impact.Priority
	}
	if r.RecruitStatus == "OPEN" && now.Before(next.Deadline) {
		impact.Available = max(0, empty)
	}
	if critical {
		impact.previous, err = arrangement(tx, r)
		if err != nil {
			return impact, err
		}
	}
	// Bind both who and what, so two equally sized cohorts cannot be substituted.
	raw, err := json.Marshal([]any{r.ID, r.Version, next, impact.rows, impact})
	if err != nil {
		return impact, err
	}
	impact.Token = s.Cipher.Digest(string(raw))
	return impact, nil
}

func (s *Service) occurrenceImpact(tx *gorm.DB, r domain.Recruitment) (AdmissionImpact, error) {
	return s.admissionImpact(tx, r, r.RecruitmentFields, true)
}

func (s *Service) reconfirmAdmissions(tx *gorm.DB, r domain.Recruitment, impact AdmissionImpact, changed string) error {
	// Keep the exact change with the archived version, even if the team is
	// edited again. Application and invitation reviews decode only Arrangement.
	snapshot, err := json.Marshal(struct {
		Arrangement
		MemberSummary string `json:"member_summary,omitempty"`
	}{impact.previous, impact.memberSummary(changed)})
	if err != nil {
		return err
	}
	revision := domain.AdmissionRevision{RecruitmentID: r.ID, Version: r.TermsVersion, Snapshot: snapshot, Changed: changed, CreatedAt: shared.Now()}
	if err := tx.Create(&revision).Error; err != nil {
		return err
	}
	r.TermsVersion++
	if err := tx.Model(&r).UpdateColumn("terms_version", r.TermsVersion).Error; err != nil {
		return err
	}
	return s.updateAdmissions(tx, r, impact, changed)
}

func (s *Service) updateAdmissions(tx *gorm.DB, r domain.Recruitment, impact AdmissionImpact, changed string) error {
	if err := updateRoleOffers(tx, r, impact, changed); err != nil {
		return err
	}
	if !shared.Now().Before(r.Deadline) {
		if err := s.invalidateApplications(tx, r.ID, "deadline_passed", nil); err != nil {
			return err
		}
		return s.syncQueue(tx, r, "")
	}
	// First end the records that no longer qualify. Never extend an invitation
	// that was already shortened by an earlier deadline change.
	if err := expireInvites(tx, "recruitment_id=? AND NOT EXISTS(SELECT 1 FROM active_invitations a WHERE a.id=invitations.id)", r.ID); err != nil {
		return err
	}
	if err := tx.Model(&domain.Invitation{}).Where("recruitment_id=? AND status='PENDING' AND expires_at>?", r.ID, r.Deadline).Update("expires_at", r.Deadline).Error; err != nil {
		return err
	}
	for _, row := range impact.rows {
		if row.Unchanged {
			// Advance only current consent. A previous, unanswered change
			// continues to reference the original snapshot.
			if row.Kind == "application" || row.Kind == "invitation" {
				var model any = &domain.Application{}
				if row.Kind == "invitation" {
					model = &domain.Invitation{}
				}
				if err := tx.Model(model).Where("id=? AND terms_version=?", row.ID, r.TermsVersion-1).Update("terms_version", r.TermsVersion).Error; err != nil {
					return err
				}
			}
			continue
		}
		switch row.Kind {
		case "wait":
			if changed == "岗位分工" && row.Eligible {
				var w domain.WaitEntry
				if err := tx.Take(&w, "id=?", row.ID).Error; err != nil {
					return err
				}
				if err := s.reconfirmWait(tx, &w); err != nil {
					return err
				}
			}
		case "application":
			if !row.Eligible {
				var a domain.Application
				if err := tx.Take(&a, "id=?", row.ID).Error; err != nil {
					return err
				}
				if err := s.applicationResult(tx, a, "INVALIDATED", "eligibility_changed"); err != nil {
					return err
				}
				continue
			}
			if !impact.Critical {
				continue
			}
			if err := tx.Model(&domain.Application{}).Where("id=? AND status='PENDING'", row.ID).Updates(map[string]any{"reconfirm": true, "wait_request": ""}).Error; err != nil {
				return err
			}
			kind := "APPLICATION_RECONFIRM"
			if strings.Contains(changed, "费用") {
				kind = "APPLICATION_FEE_CHANGED"
			}
			if err := s.Notification.Notify(tx, row.UserID, kind, row.ID, r.ID); err != nil {
				return err
			}
		case "invitation":
			if !impact.Critical || !row.Eligible {
				continue
			}
			current, err := pendingInvite(tx, r.ID, row.UserID)
			if err != nil {
				return err
			}
			if current == row.ID {
				if err := s.Notification.Notify(tx, row.UserID, "INVITATION_CHANGED", row.ID, r.ID); err != nil {
					return err
				}
			}
		}
	}
	mode := ""
	if impact.Critical && changed != "岗位分工" {
		mode = "terms"
	}
	return s.syncQueue(tx, r, mode)
}

// Public fields only. Keep member-only meeting notes and personal conflicts
// out of snapshots, including when one week has a different venue.
type PublicSession struct {
	ID           shared.ID `json:"id,string"`
	StartAt      time.Time `json:"start_at"`
	EndAt        time.Time `json:"end_at"`
	LocationType string    `json:"location_type"`
	Location     string    `json:"location"`
}

type Arrangement struct {
	RolePlan     []domain.Role   `json:"role_plan,omitempty"`
	FeeType      string          `json:"fee_type"`
	FeeNote      string          `json:"fee_note"`
	Requirements string          `json:"requirements"`
	TimeType     string          `json:"time_type"`
	TimeNote     string          `json:"time_note"`
	Location     string          `json:"location"`
	LocationType string          `json:"location_type"`
	Sessions     []PublicSession `json:"sessions"`
	Total        int             `json:"total"`
}

func arrangement(tx *gorm.DB, r domain.Recruitment) (Arrangement, error) {
	a := Arrangement{FeeType: r.FeeType, FeeNote: r.FeeNote, Requirements: r.Requirements, TimeType: r.TimeType, TimeNote: r.TimeNote, Location: r.Location, LocationType: r.LocationType, Sessions: []PublicSession{}}
	a.RolePlan = r.RolePlan
	var rows []domain.Occurrence
	if err := tx.Where("recruitment_id=? AND status<>'SUPERSEDED'", r.ID).Order("start_at,id").Find(&rows).Error; err != nil {
		return a, err
	}
	a.Total = len(rows)
	now := shared.Now()
	for _, o := range rows {
		if o.Status != "SCHEDULED" || !o.StartAt.After(now) {
			continue
		}
		location, kind := o.Location, o.LocationType
		if kind == "" {
			location, kind = r.Location, r.LocationType
		}
		a.Sessions = append(a.Sessions, PublicSession{o.ID, o.StartAt, o.EndAt, kind, location})
	}
	return a, nil
}
