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
	t := shared.Now()
	if err := db.Model(&domain.Application{}).Joins("JOIN recruitments r ON r.id=applications.recruitment_id").
		Where("r.owner_id=? AND applications.status='PENDING' AND r.activity_status='ACTIVE' AND r.moderation_status='NORMAL' AND r.recruit_status<>'CLOSED' AND r.deadline>?", user, t).Count(&counts.PendingApplications).Error; err != nil {
		return counts, err
	}
	if err := db.Model(&domain.Transfer{}).Where("to_user=? AND status='PENDING' AND expires_at>?", user, t).Count(&counts.PendingTransfers).Error; err != nil {
		return counts, err
	}
	if err := db.Table("active_invitations").Where("user_id=?", user).Count(&counts.PendingInvitations).Error; err != nil {
		return counts, err
	}
	if err := db.Table("wait_tasks").Where("user_id=?", user).Count(&counts.PendingWaitlist).Error; err != nil {
		return counts, err
	}
	return counts, nil
}
