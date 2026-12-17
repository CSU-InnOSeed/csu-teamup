package application

import (
	"errors"
	"strings"
	"time"

	chatstore "csu-teamup/internal/modules/chat/infrastructure"
	"csu-teamup/internal/modules/recruitment/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

type RoleProposal struct {
	Version       int       `json:"version"`
	ApplicationID shared.ID `json:"application_id,string,omitempty"`
	MembershipID  shared.ID `json:"membership_id,string,omitempty"`
	ToID          string    `json:"to_id"`
	Message       string    `json:"message"`
}

type RoleDecision struct {
	AdmissionConsent
	ToID string `json:"to_id"`
}

type RoleOfferView struct {
	domain.RoleOffer
	Terms      *AdmissionReview `json:"terms,omitempty"`
	ServerTime time.Time        `json:"server_time"`
}

func hasRoleOffer(tx *gorm.DB, application shared.ID) (bool, error) {
	var pending bool
	err := tx.Raw("SELECT EXISTS(SELECT 1 FROM active_role_offers WHERE application_id=?)", application).Scan(&pending).Error
	return pending, err
}

func closeRoleOffers(tx *gorm.DB, team shared.ID, status, where string, args ...any) error {
	return tx.Model(&domain.RoleOffer{}).Where("recruitment_id=? AND status='PENDING'", team).Where(where, args...).
		Updates(map[string]any{"status": status, "decided_at": shared.Now()}).Error
}

// Offers are private to the current captain and the intended student. Include
// a review token only on that student's copy of an active offer.
func (s *Service) roleOffer(tx *gorm.DB, r domain.Recruitment, viewer, target, application, member shared.ID) (*RoleOfferView, error) {
	if len(r.RolePlan) == 0 || (viewer != target && viewer != r.OwnerID) || viewer == 0 {
		return nil, nil
	}
	query := tx.Where("recruitment_id=? AND owner_id=? AND user_id=?", r.ID, r.OwnerID, target)
	if application != 0 {
		query = query.Where("application_id=?", application)
	}
	if member != 0 {
		query = query.Where("membership_id=?", member)
	}
	var o domain.RoleOffer
	if err := query.Order("id DESC").Limit(1).Find(&o).Error; err != nil || o.ID == 0 {
		return nil, err
	}
	v := &RoleOfferView{RoleOffer: o, ServerTime: shared.Now()}
	if o.Status != "PENDING" {
		return v, nil
	}
	var live bool
	if err := tx.Raw("SELECT EXISTS(SELECT 1 FROM active_role_offers WHERE id=?)", o.ID).Scan(&live).Error; err != nil {
		return nil, err
	}
	if !live {
		v.Status = "INVALIDATED"
		if !o.ExpiresAt.After(shared.Now()) {
			v.Status = "EXPIRED"
		}
		return v, nil
	}
	if viewer == target {
		terms, err := s.admissionReview(tx, r, target, o.ID, o.TermsVersion)
		if err != nil {
			return nil, err
		}
		v.Terms = terms
	}
	return v, nil
}

func (c Commands) SetFlexibility(user, id shared.ID, flexible bool) error {
	tx := c.tx
	a, r, err := lockApplication(tx, id)
	if err != nil {
		return err
	}
	if user != a.UserID {
		return shared.ErrMissing
	}
	if a.Status != "PENDING" || len(r.RolePlan) == 0 || !shared.Now().Before(r.Deadline) || (flexible && !pending(a, r, shared.Now())) {
		return shared.ErrState
	}
	if flexible {
		if err := c.service.eligibility(tx, r, user); err != nil {
			return err
		}
	} else {
		if err := closeRoleOffers(tx, r.ID, "WITHDRAWN", "application_id=?", id); err != nil {
			return err
		}
	}
	return tx.Model(&a).Update("flexible", flexible).Error
}

func (c Commands) ProposeRole(user, id shared.ID, in RoleProposal) (domain.RoleOffer, error) {
	s, tx := c.service, c.tx
	var r domain.Recruitment
	var o domain.RoleOffer
	if err := storage.Lock(tx, &r, id); err != nil {
		return o, err
	}
	if r.OwnerID != user || r.ModerationStatus != "NORMAL" {
		return o, shared.ErrMissing
	}
	in.Message = strings.TrimSpace(in.Message)
	if (in.ApplicationID == 0) == (in.MembershipID == 0) || !shared.ValidLength(in.Message, 1, 300) || len(r.RolePlan) == 0 {
		return o, shared.ErrInvalid
	}
	if in.Version != r.Version {
		return o, shared.ErrVersion
	}
	if r.ActivityStatus != "ACTIVE" {
		return o, shared.ErrState
	}
	if _, err := s.Campus.RequireCampus(tx, user); err != nil {
		return o, err
	}
	if err := s.syncQueue(tx, r, ""); err != nil {
		return o, err
	}
	now := shared.Now()
	o = domain.RoleOffer{ID: s.ID(), OwnerID: user, RecruitmentID: id, ApplicationID: in.ApplicationID, MembershipID: in.MembershipID,
		ToID: in.ToID, Message: in.Message, Status: "PENDING", TermsVersion: r.TermsVersion, CreatedAt: now}
	if in.ApplicationID != 0 {
		var a domain.Application
		if err := tx.Take(&a, "id=? AND recruitment_id=?", in.ApplicationID, id).Error; err != nil {
			return o, storage.Missing(err)
		}
		if !pending(a, r, now) || !a.Flexible || a.TermsVersion != r.TermsVersion {
			return o, shared.ErrState
		}
		if err := s.eligibility(tx, r, a.UserID); err != nil {
			return o, err
		}
		if err := s.joinable(tx, &r); err != nil {
			return o, err
		}
		o.UserID, o.FromID, o.FromName, o.ExpiresAt = a.UserID, a.RoleID, a.IntendedRole, r.Deadline
	} else {
		var m domain.Membership
		if err := tx.Take(&m, "id=? AND recruitment_id=? AND left_at IS NULL AND user_id<>?", in.MembershipID, id, user).Error; err != nil {
			return o, storage.Missing(err)
		}
		if _, err := s.Campus.RequireCampus(tx, m.UserID); err != nil {
			return o, err
		}
		if err := loadRoles(tx, &r); err != nil {
			return o, err
		}
		o.UserID, o.FromID, o.FromName, o.ExpiresAt = m.UserID, m.RoleID, "暂不分岗", now.Add(48*time.Hour)
		if from, ok := r.Role(m.RoleID); ok {
			o.FromName = from.Name
		}
		if r.TimeType == "FIXED" && r.EndAt != nil && r.EndAt.Before(o.ExpiresAt) {
			o.ExpiresAt = *r.EndAt
		}
		if !now.Before(o.ExpiresAt) {
			return o, shared.ErrState
		}
	}
	if blocked, err := chatstore.Blocked(tx, user, o.UserID); err != nil {
		return o, err
	} else if blocked {
		return o, shared.ErrMissing
	}
	if o.FromID == in.ToID || o.FromID == "" && in.ToID == domain.GeneralRole {
		return o, shared.ErrInvalid
	}
	if _, err := roleSeat(r, in.ToID, false); err != nil {
		return o, err
	}
	target, ok := r.Role(in.ToID)
	if !ok {
		return o, shared.Problem(409, "role_changed")
	}
	o.ToName, o.Skills = target.Name, target.Skills
	var count int64
	if err := tx.Table("active_role_offers").Where("recruitment_id=? AND user_id=?", id, o.UserID).Count(&count).Error; err != nil {
		return o, err
	}
	if count > 0 {
		return o, shared.Problem(409, "role_offer_pending")
	}
	if err := tx.Create(&o).Error; err != nil {
		return o, err
	}
	return o, s.Notification.Notify(tx, o.UserID, "ROLE_OFFER", o.ID, id)
}

func (c Commands) DecideRole(user, id shared.ID, action string, in RoleDecision) (domain.RoleOffer, error) {
	s, tx := c.service, c.tx
	var r domain.Recruitment
	var o domain.RoleOffer
	if action == "accept" {
		if err := lockStudentConfirmation(tx, user); err != nil {
			return o, err
		}
	}
	if err := tx.Select("recruitment_id").Take(&o, "id=?", id).Error; err != nil {
		return o, storage.Missing(err)
	}
	if err := storage.Lock(tx, &r, o.RecruitmentID); err != nil {
		return o, err
	}
	if err := storage.Lock(tx, &o, id); err != nil {
		return o, err
	}
	recipient := o.OwnerID
	if action == "withdraw" {
		if user != o.OwnerID || user != r.OwnerID {
			return domain.RoleOffer{}, shared.ErrMissing
		}
		recipient = o.UserID
	} else if user != o.UserID {
		return domain.RoleOffer{}, shared.ErrMissing
	}
	if o.Status != "PENDING" {
		return o, nil
	}
	finish := func(status string) (domain.RoleOffer, error) {
		now := shared.Now()
		o.Status, o.DecidedAt = status, &now
		if err := tx.Save(&o).Error; err != nil {
			return o, err
		}
		return o, s.Notification.Notify(tx, recipient, "ROLE_"+status, id, r.ID)
	}
	var live bool
	if err := tx.Raw("SELECT EXISTS(SELECT 1 FROM active_role_offers WHERE id=?)", id).Scan(&live).Error; err != nil {
		return o, err
	}
	if !live {
		return finish("INVALIDATED")
	}
	if action == "withdraw" {
		return finish("WITHDRAWN")
	}
	if action == "decline" {
		if o.ApplicationID != 0 {
			if err := tx.Model(&domain.Application{}).Where("id=?", o.ApplicationID).Update("flexible", false).Error; err != nil {
				return o, err
			}
		}
		return finish("DECLINED")
	}
	if action != "accept" || in.ToID != o.ToID || in.TermsVersion != o.TermsVersion {
		return o, shared.Problem(409, "role_changed")
	}
	if err := s.syncQueue(tx, r, ""); err != nil {
		return o, err
	}
	if o.ApplicationID != 0 {
		if err := s.eligibility(tx, r, user); err != nil {
			return o, err
		}
		if err := s.joinable(tx, &r); errors.Is(err, shared.ErrFull) {
			return finish("FULL")
		} else if err != nil {
			return o, err
		}
		review, err := s.admissionReview(tx, r, user, id, o.TermsVersion)
		if err != nil {
			return o, err
		}
		if err := review.verify(in.AdmissionConsent, true); err != nil {
			return o, err
		}
	} else if err := loadRoles(tx, &r); err != nil {
		return o, err
	}
	now := shared.Now()
	if !now.Before(o.ExpiresAt) || o.ApplicationID != 0 && !now.Before(r.Deadline) {
		return finish("INVALIDATED")
	}
	if _, err := roleSeat(r, o.ToID, false); err != nil {
		return finish("FULL")
	}
	if o.ApplicationID != 0 {
		var a domain.Application
		if err := storage.Lock(tx, &a, o.ApplicationID); err != nil {
			return o, err
		}
		if !pending(a, r, now) || a.UserID != user || !a.Flexible || a.RoleID != o.FromID || a.TermsVersion != o.TermsVersion {
			return finish("INVALIDATED")
		}
		if err := s.addMember(tx, r, user, now, o.ToID, false); err != nil {
			return o, err
		}
		if err := s.applicationResult(tx, a, "ACCEPTED", ""); err != nil {
			return o, err
		}
	} else {
		result := tx.Model(&domain.Membership{}).Where("id=? AND recruitment_id=? AND user_id=? AND left_at IS NULL AND role_id=?", o.MembershipID, r.ID, user, o.FromID).Update("role_id", o.ToID)
		if result.Error != nil {
			return o, result.Error
		}
		if result.RowsAffected != 1 {
			return finish("INVALIDATED")
		}
		if err := s.syncQueue(tx, r, ""); err != nil {
			return o, err
		}
	}
	return finish("ACCEPTED")
}
