package application

import (
	"csu-teamup/internal/modules/governance/domain"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

func (s *Service) Audit(tx *gorm.DB, admin shared.ID, action string, object shared.ID, reason string) error {
	return tx.Create(&domain.Audit{ID: s.ID(), AdminID: admin, Action: action, ObjectID: object, Reason: reason}).Error
}
