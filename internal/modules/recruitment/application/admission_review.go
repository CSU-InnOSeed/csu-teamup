package application

import (
	"encoding/json"
	"strings"

	"csu-teamup/internal/modules/recruitment/domain"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

type AdmissionReview struct {
	Arrangement
	Version           int          `json:"version"`
	Previous          *Arrangement `json:"previous,omitempty"`
	LatestChange      string       `json:"latest_change,omitempty"`
	Conflicts         []Conflict   `json:"conflicts,omitempty"`
	ReviewToken       string       `json:"review_token,omitempty"`
	NeedsConfirmation bool         `json:"needs_confirmation"`
	FeeConfirmation   bool         `json:"fee_confirmation"`
	UnknownPlace      bool         `json:"unknown_place"`
}

type AdmissionConsent struct {
	RoleID          string `json:"role_id"`
	TermsVersion    int    `json:"terms_version"`
	ReviewToken     string `json:"review_token"`
	ConfirmTerms    bool   `json:"confirm_terms"`
	ConfirmFee      bool   `json:"confirm_fee"`
	ConfirmConflict bool   `json:"confirm_conflict"`
}

func unknownPlace(location string) bool {
	location = strings.TrimSpace(location)
	return shared.OneOf(location, "", "线上", "线下", "未知", "另行通知", "待通知") || strings.Contains(location, "待定") || strings.Contains(location, "待确认")
}

// A zero reviewer is a public preview. Never fetch another student's calendar
// or issue an acceptance token to a sender.
func (s *Service) admissionReview(tx *gorm.DB, r domain.Recruitment, reviewer, ref shared.ID, version int) (*AdmissionReview, error) {
	current, err := arrangement(tx, r)
	if err != nil {
		return nil, err
	}
	v := &AdmissionReview{Arrangement: current, Version: r.TermsVersion, FeeConfirmation: r.FeeType != "FREE"}
	if version != r.TermsVersion {
		var revision domain.AdmissionRevision
		if err := tx.Take(&revision, "recruitment_id=? AND version=?", r.ID, version).Error; err != nil {
			return nil, err
		}
		var previous Arrangement
		if err := json.Unmarshal(revision.Snapshot, &previous); err != nil {
			return nil, err
		}
		v.Previous = &previous
		v.LatestChange = revision.Changed
		if version+1 != r.TermsVersion {
			var latest domain.AdmissionRevision
			if err := tx.Select("changed").Take(&latest, "recruitment_id=? AND version=?", r.ID, r.TermsVersion-1).Error; err != nil {
				return nil, err
			}
			v.LatestChange = latest.Changed
		}
	}
	if len(current.Sessions) == 0 {
		v.UnknownPlace = unknownPlace(current.Location)
	}
	for _, o := range current.Sessions {
		v.UnknownPlace = v.UnknownPlace || unknownPlace(o.Location)
	}
	if reviewer != 0 {
		v.Conflicts, err = scheduleConflicts(tx, reviewer, r.ID)
		if err != nil {
			return nil, err
		}
		// Similar time/title values can come from different sessions. Bind IDs and
		// versions to the review without exposing private identifiers in the API.
		var sources [][2]int64
		for _, c := range v.Conflicts {
			sources = append(sources, [2]int64{int64(c.OtherID), int64(c.OtherVersion)})
		}
		raw, err := json.Marshal([]any{reviewer, ref, r.ID, r.TermsVersion, current, v.Conflicts, sources})
		if err != nil {
			return nil, err
		}
		v.ReviewToken = s.Cipher.Digest(string(raw))
	}
	v.NeedsConfirmation = v.Previous != nil || v.FeeConfirmation || v.UnknownPlace || len(current.Sessions) == 0 || len(v.Conflicts) > 0
	return v, nil
}

func (v AdmissionReview) verify(in AdmissionConsent, joining bool) error {
	if v.Version != in.TermsVersion || v.ReviewToken == "" || v.ReviewToken != in.ReviewToken {
		return shared.Problem(409, "review_changed")
	}
	if (v.NeedsConfirmation && !in.ConfirmTerms) || (joining && v.FeeConfirmation && !in.ConfirmFee) || (len(v.Conflicts) > 0 && !in.ConfirmConflict) {
		return shared.Problem(409, "confirmation_required")
	}
	return nil
}

func (c Commands) ReconfirmApplication(user, id shared.ID, in AdmissionConsent) (domain.Application, error) {
	tx, s := c.tx, c.service
	a, r, err := lockApplication(tx, id)
	if err != nil {
		return a, err
	}
	if a.UserID != user {
		return domain.Application{}, shared.ErrMissing
	}
	if !a.Reconfirm || a.Status != "PENDING" || r.ActivityStatus != "ACTIVE" || r.ModerationStatus != "NORMAL" || r.RecruitStatus != "OPEN" || !shared.Now().Before(r.Deadline) {
		return a, shared.ErrState
	}
	if _, err := s.Campus.RequireCampus(tx, r.OwnerID); err != nil {
		return a, err
	}
	if err := s.eligibility(tx, r, user); err != nil {
		return a, err
	}
	review, err := s.admissionReview(tx, r, user, id, a.TermsVersion)
	if err != nil {
		return a, err
	}
	if err := review.verify(in, false); err != nil {
		return a, err
	}
	if len(r.RolePlan) > 0 {
		role, ok := r.Role(in.RoleID)
		if !ok {
			return a, shared.Problem(409, "role_changed")
		}
		a.RoleID, a.IntendedRole = role.ID, role.Name
	} else {
		a.RoleID, a.Flexible = "", false
	}
	a.TermsVersion, a.RecruitmentVersion, a.Reconfirm = r.TermsVersion, r.Version, false
	if err := tx.Save(&a).Error; err != nil {
		return a, err
	}
	return a, s.Notification.Notify(tx, r.OwnerID, "APPLICATION_PENDING", id, r.ID)
}
