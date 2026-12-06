package application

import (
	"csu-teamup/internal/modules/recruitment/domain"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

func (s *Service) EnsureNoActiveOwnership(tx *gorm.DB, user shared.ID) error {
	var count int64
	if err := tx.Model(&domain.Recruitment{}).Where("owner_id=? AND activity_status='ACTIVE'", user).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return shared.Problem(409, "active_recruitments_owned")
	}
	return nil
}
