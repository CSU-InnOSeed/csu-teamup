package application

import (
	"csu-teamup/internal/modules/campus/domain"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

func (s *Service) EraseUserData(tx *gorm.DB, user shared.ID) error {
	if err := tx.Where("user_id=?", user).Delete(&domain.Identity{}).Error; err != nil {
		return err
	}
	return tx.Model(&domain.Verification{}).Where("user_id=?", user).Updates(map[string]any{
		"names": nil, "student_digest": "", "status": gorm.Expr("CASE WHEN status='PENDING' THEN 'WITHDRAWN' ELSE status END"),
	}).Error
}
