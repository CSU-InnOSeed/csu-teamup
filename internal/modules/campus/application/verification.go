package application

import (
	"context"
	campusstore "csu-teamup/internal/modules/campus/infrastructure"
	"encoding/json"
	"errors"
	"strings"
	"time"

	assetdomain "csu-teamup/internal/modules/asset/domain"
	"csu-teamup/internal/modules/campus/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type VerificationInput struct {
	SchoolID       shared.ID  `json:"school_id,string"`
	CampusID       shared.ID  `json:"campus_id,string"`
	Name           string     `json:"name"`
	StudentNo      string     `json:"student_no"`
	Note           string     `json:"note"`
	ConsentVersion string     `json:"consent_version"`
	CardExpiresAt  *time.Time `json:"card_expires_at"`
	Assets         []string   `json:"asset_ids"`
}

type documentFields struct {
	Name      string `json:"name"`
	StudentNo string `json:"student_no"`
	Note      string `json:"note"`
}

type VerificationView struct {
	VerificationLabels
	Verification domain.Verification `json:"verification"`
	Document     documentFields      `json:"document"`
	Assets       []string            `json:"asset_ids"`
}

func (s *Service) VerifySubmit(ctx context.Context, user shared.ID, in VerificationInput) (domain.Verification, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.StudentNo = strings.TrimSpace(in.StudentNo)
	if !shared.ValidLength(in.Name, 2, 50) || !shared.ValidLength(in.StudentNo, 2, 40) || !shared.ValidLength(in.Note, 0, 300) || !shared.ValidLength(in.ConsentVersion, 1, 100) || len(in.Assets) < 1 || len(in.Assets) > 3 {
		return domain.Verification{}, shared.ErrInvalid
	}
	ids, err := shared.ParseIDs(in.Assets)
	if err != nil {
		return domain.Verification{}, err
	}
	clear, err := json.Marshal(documentFields{in.Name, in.StudentNo, in.Note})
	if err != nil {
		return domain.Verification{}, err
	}
	names, err := s.Cipher.Seal(clear)
	if err != nil {
		return domain.Verification{}, err
	}
	v := domain.Verification{ID: s.ID(), UserID: user, SchoolID: in.SchoolID, CampusID: in.CampusID, Names: names, StudentDigest: s.Cipher.Digest("student:" + in.StudentNo), Status: "PENDING", Version: 1, ConsentVersion: in.ConsentVersion, CardExpiresAt: in.CardExpiresAt}
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		status, err := s.Account.LockUserStatus(tx, user)
		if err != nil {
			return err
		}
		if status != "ACTIVE" {
			return shared.ErrForbidden
		}
		var c domain.Campus
		if err := campusstore.SelectCampus(tx, in.SchoolID, in.CampusID, &c); err != nil {
			return err
		}
		if err := s.checkSchoolChange(tx, user, in.SchoolID); err != nil {
			return err
		}
		p, err := s.Governance.Policy(tx)
		if err != nil {
			return err
		}
		now := shared.Now()
		if err := v.CheckCardExpiry(now); err != nil {
			return err
		}
		v.ReviewBy = now.AddDate(0, 0, p.ReviewTimeoutDays)
		v.ValidityMonths = p.VerificationMonths
		if err := tx.Create(&v).Error; err != nil {
			return err
		}
		if err := s.Bindings.BindAssets(tx, user, v.ID, assetdomain.AssetVerification, ids); err != nil {
			return err
		}
		return s.Notification.EnqueueVerificationReview(tx, v.ID)
	})
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		err = shared.Problem(409, "verification_pending")
	}
	return v, err
}

func (s *Service) checkSchoolChange(tx *gorm.DB, user, school shared.ID) error {
	i, err := s.Identity(tx, user)
	if err != nil {
		return err
	}
	if i.UserID != 0 && i.SchoolID != school {
		return s.Recruitment.EnsureNoActiveOwnership(tx, user)
	}
	return nil
}

func (s *Service) VerificationDetail(ctx context.Context, admin, user, id shared.ID) (VerificationView, error) {
	db := s.DB.WithContext(ctx)
	var row VerificationRow
	q := adminVerifications(db)
	if admin == 0 {
		q = db.Table("verifications v").Select("v.*").Where("v.user_id=?", user)
	}
	if err := q.Take(&row, "v.id=?", id).Error; err != nil {
		return VerificationView{}, storage.Missing(err)
	}
	v := row.Verification
	if admin != 0 {
		if err := s.Governance.Audit(db, admin, "read_verification", id, ""); err != nil {
			return VerificationView{}, err
		}
	}
	var info documentFields
	if len(v.Names) > 0 {
		raw, err := s.Cipher.Open(v.Names)
		if err != nil {
			return VerificationView{}, err
		}
		if err := json.Unmarshal(raw, &info); err != nil {
			return VerificationView{}, err
		}
	}
	assets, err := s.Bindings.AssetIDs(db, assetdomain.AssetVerification, v.ID)
	return VerificationView{VerificationLabels: row.VerificationLabels, Verification: v, Document: info, Assets: assets}, err
}

func (s *Service) MyVerification(ctx context.Context, user shared.ID) (map[string]any, error) {
	db := s.DB.WithContext(ctx)
	i, err := s.Identity(db, user)
	if err != nil {
		return nil, err
	}
	var requests []domain.Verification
	if err := db.Where("user_id=?", user).Order("id DESC").Limit(20).Find(&requests).Error; err != nil {
		return nil, err
	}
	state := "UNVERIFIED"
	if len(requests) > 0 {
		state = requests[0].Status
	}
	switch {
	case i.Valid(shared.Now()):
		state = "APPROVED"
	case state == "APPROVED" && i.RevokedAt != nil:
		state = "REVOKED"
	case state == "APPROVED":
		state = "EXPIRED"
	}
	result := map[string]any{"status": state, "verified": i.Valid(shared.Now()), "requests": requests}
	if i.UserID != 0 {
		result["identity"] = i
	}
	return result, nil
}

type Decision struct {
	Version                int        `json:"version"`
	Reason                 string     `json:"reason"`
	ValidUntil             *time.Time `json:"valid_until"`
	CorrectedCardExpiresAt *time.Time `json:"corrected_card_expires_at"`
	ClearCardExpiry        bool       `json:"clear_card_expiry"`
}

func cardExpiryLabel(expiry *time.Time) string {
	if expiry == nil {
		return "未填写"
	}
	return expiry.In(shared.Shanghai()).Format(time.DateOnly)
}

func (s *Service) DecideVerification(ctx context.Context, actor, id shared.ID, action string, d Decision) error {
	correcting := d.CorrectedCardExpiresAt != nil || d.ClearCardExpiry
	if correcting {
		if action != "APPROVED" || (d.ClearCardExpiry && d.CorrectedCardExpiresAt != nil) {
			return shared.Problem(422, "invalid_card_expiry_correction")
		}
		d.Reason = strings.TrimSpace(d.Reason)
		if !shared.ValidLength(d.Reason, 1, 300) {
			return shared.Problem(422, "card_expiry_reason_required")
		}
	}
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(storage.IdentityWriteLock).Error; err != nil {
			return err
		}
		var v domain.Verification
		if err := tx.Take(&v, "id=?", id).Error; err != nil {
			return storage.Missing(err)
		}
		status, err := s.Account.LockUserStatus(tx, v.UserID)
		if err != nil {
			return err
		}
		if err := storage.Lock(tx, &v, id); err != nil {
			return err
		}
		if action == "WITHDRAWN" && actor != v.UserID {
			return shared.ErrMissing
		}
		t := shared.Now()
		if err := v.CheckDecision(action, d.Version, t); err != nil {
			return err
		}
		var correctionNote string
		if action == "APPROVED" {
			if status != "ACTIVE" {
				return shared.ErrState
			}
			var campus domain.Campus
			if err := campusstore.SelectCampus(tx, v.SchoolID, v.CampusID, &campus); err != nil {
				return err
			}
			if err := s.checkSchoolChange(tx, v.UserID, v.SchoolID); err != nil {
				return err
			}
			if correcting {
				before, after := cardExpiryLabel(v.CardExpiresAt), cardExpiryLabel(d.CorrectedCardExpiresAt)
				if before == after {
					return shared.Problem(422, "unchanged_card_expiry")
				}
				correctionNote = "证件到期日期由 " + before + " 更正为 " + after + "。" + d.Reason
				// Only an explicit clear may remove an existing card limit.
				v.CardExpiresAt = d.CorrectedCardExpiresAt
			}
			until, err := v.ApprovalExpiry(t, d.ValidUntil)
			if err != nil {
				return err
			}
			previous, err := s.Identity(tx, v.UserID)
			if err != nil {
				return err
			}
			if previous.UserID != 0 && !previous.Valid(t) {
				if err := s.Recruitment.PauseOwned(tx, v.UserID); err != nil {
					return err
				}
			}
			i := domain.Identity{UserID: v.UserID, SchoolID: v.SchoolID, CampusID: v.CampusID, CityID: campus.CityID, StudentDigest: v.StudentDigest, ValidUntil: until, VerificationID: v.ID}
			if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&i).Error; err != nil {
				return err
			}
		}
		if action == "REJECTED" && !shared.ValidLength(strings.TrimSpace(d.Reason), 1, 300) {
			return shared.ErrInvalid
		}
		update := map[string]any{"status": action, "reason": d.Reason, "version": v.Version + 1, "decided_at": t}
		if correcting {
			update["card_expires_at"] = v.CardExpiresAt
			if err := s.Governance.Audit(tx, actor, "verification_card_expiry_corrected", v.ID, correctionNote); err != nil {
				return err
			}
		}
		if action != "WITHDRAWN" {
			update["reviewer_id"] = actor
		}
		if err := tx.Model(&v).Updates(update).Error; err != nil {
			return err
		}
		if err := s.Bindings.ExtendAssets(tx, assetdomain.AssetVerification, v.ID, t.AddDate(0, 0, 30)); err != nil {
			return err
		}
		if action == "WITHDRAWN" {
			return nil
		}
		if action == "APPROVED" {
			if err := s.Recruitment.RecordResumeTargets(tx, v.UserID); err != nil {
				return err
			}
		}
		if err := s.Governance.Audit(tx, actor, "verification_"+action, v.ID, d.Reason); err != nil {
			return err
		}
		return s.Notification.Notify(tx, v.UserID, "VERIFICATION_"+action, v.ID, 0)
	})
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return shared.Problem(409, "student_number_unavailable")
	}
	return err
}
