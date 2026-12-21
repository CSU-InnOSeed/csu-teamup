package application

import (
	"context"
	"strings"

	"csu-teamup/internal/modules/campus/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

func (s *Service) RevokeIdentity(ctx context.Context, admin, user shared.ID, reason string) error {
	reason = strings.TrimSpace(reason)
	if !shared.ValidLength(reason, 1, 300) {
		return shared.ErrInvalid
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(storage.IdentityWriteLock).Error; err != nil {
			return err
		}
		i, err := s.Identity(tx, user)
		if err != nil {
			return err
		}
		if i.UserID == 0 {
			return shared.ErrMissing
		}
		if i.RevokedAt != nil {
			return nil
		}
		t := shared.Now()
		if err := tx.Model(&i).Update("revoked_at", t).Error; err != nil {
			return err
		}
		if err := tx.Model(&domain.Verification{}).Where("id=? AND status='APPROVED'", i.VerificationID).Updates(map[string]any{
			"status": "REVOKED", "reason": reason, "decided_at": t, "reviewer_id": admin, "version": gorm.Expr("version+1"),
		}).Error; err != nil {
			return err
		}
		if err := s.Recruitment.PauseOwned(tx, user); err != nil {
			return err
		}
		if err := s.Notification.Notify(tx, user, "VERIFICATION_REVOKED", i.VerificationID, 0); err != nil {
			return err
		}
		return s.Governance.Audit(tx, admin, "verification_revoked", user, reason)
	})
}

type VerificationLabels struct {
	ApplicantNickname string `json:"applicant_nickname,omitempty"`
	SchoolName        string `json:"school_name,omitempty"`
	CampusName        string `json:"campus_name,omitempty"`
}

type VerificationRow struct {
	domain.Verification
	VerificationLabels
}

func adminVerifications(db *gorm.DB) *gorm.DB {
	return db.Table("verifications v").
		Select("v.*, u.nickname AS applicant_nickname, s.name AS school_name, c.name AS campus_name").
		Joins("LEFT JOIN users u ON u.id = v.user_id").
		Joins("LEFT JOIN schools s ON s.id = v.school_id").
		Joins("LEFT JOIN campuses c ON c.id = v.campus_id AND c.school_id = v.school_id")
}

func (s *Service) VerificationQueue(ctx context.Context, status string, limit, offset int) ([]VerificationRow, error) {
	q := adminVerifications(s.DB.WithContext(ctx))
	if status != "" {
		q = q.Where("v.status=?", status)
	}
	out := make([]VerificationRow, 0)
	err := q.Order("v.created_at,v.id").Limit(limit).Offset(offset).Find(&out).Error
	return out, err
}
