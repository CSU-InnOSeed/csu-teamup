package infrastructure

import (
	"csu-teamup/internal/modules/recruitment/domain"
	"csu-teamup/internal/shared"
	"errors"
	"gorm.io/gorm"
)

func CurrentMembership(tx *gorm.DB, user, id shared.ID) (domain.Membership, error) {
	var m domain.Membership
	if user == 0 {
		return m, nil
	}
	err := tx.Take(&m, "recruitment_id=? AND user_id=? AND left_at IS NULL", id, user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = nil
	}
	return m, err
}

func AccountCounts(db *gorm.DB, user shared.ID) (domain.AccountCounts, error) {
	var counts domain.AccountCounts
	if err := db.Model(&domain.Recruitment{}).Where("owner_id=?", user).Count(&counts.Owned).Error; err != nil {
		return counts, err
	}
	if err := db.Model(&domain.Membership{}).Where("user_id=? AND role='MEMBER' AND left_at IS NULL", user).Count(&counts.Joined).Error; err != nil {
		return counts, err
	}
	err := db.Raw(`SELECT count(*) AS pending_total,
 count(*) FILTER (WHERE kind='APPLICATION_PENDING') AS pending_applications,
 count(*) FILTER (WHERE kind='TRANSFER_PENDING') AS pending_transfers,
 count(*) FILTER (WHERE kind='INVITATION_PENDING') AS pending_invitations,
 count(*) FILTER (WHERE kind LIKE 'WAITLIST_%') AS pending_waitlist
 FROM actionable_tasks WHERE user_id=?`, user).Scan(&counts).Error
	return counts, err
}
