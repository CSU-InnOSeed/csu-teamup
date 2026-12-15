package application

import (
	"csu-teamup/internal/modules/governance/domain"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
	"time"
)

func (s *Service) EraseUserData(tx *gorm.DB, user shared.ID) error {
	for _, model := range []any{&domain.Event{}, &domain.Appeal{}, &domain.Feedback{}} {
		if err := tx.Where("user_id=?", user).Delete(model).Error; err != nil {
			return err
		}
	}
	return tx.Model(&domain.Report{}).Where("user_id=?", user).Update("description", "").Error
}

func (s *Service) HasOpenReports(tx *gorm.DB, id shared.ID) (bool, error) {
	var count int64
	err := tx.Model(&domain.Report{}).Where("context_id=? AND status IN ('OPEN','IN_REVIEW')", id).Count(&count).Error
	return count > 0, err
}

func (s *Service) PurgeExpired(tx *gorm.DB, at time.Time) error {
	if err := tx.Exec("DELETE FROM wait_vacancies WHERE closed_at IS NOT NULL AND created_at<?", at.AddDate(0, 0, -90)).Error; err != nil {
		return err
	}
	expired := tx.Model(&domain.Report{}).Select("id").Where("object_type='CHAT' AND decided_at<=?", at.AddDate(0, 0, -30))
	for _, model := range []any{&domain.ChatEvidence{}, &domain.ChatReceipt{}} {
		if err := tx.Where("report_id IN (?)", expired).Delete(model).Error; err != nil {
			return err
		}
	}
	if err := tx.Model(&domain.Report{}).Where("id IN (?) AND description<>''", expired).Update("description", "").Error; err != nil {
		return err
	}
	if err := tx.Where("created_at<?", at.AddDate(0, 0, -90)).Delete(&domain.Event{}).Error; err != nil {
		return err
	}
	return tx.Where("created_at<?", at.AddDate(0, 0, -180)).Delete(&domain.Audit{}).Error
}
