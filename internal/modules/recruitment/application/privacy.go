package application

import (
	"csu-teamup/internal/modules/recruitment/domain"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
	"time"
)

func (s *Service) EraseUserData(tx *gorm.DB, user shared.ID) error {
	if err := tx.Delete(&domain.CalendarPreferences{}, "user_id=?", user).Error; err != nil {
		return err
	}
	if err := tx.Delete(&domain.StartReminder{}, "user_id=?", user).Error; err != nil {
		return err
	}
	if err := tx.Delete(&domain.Attendance{}, "membership_id IN (SELECT id FROM memberships WHERE user_id=?)", user).Error; err != nil {
		return err
	}
	for _, model := range []any{&domain.Favorite{}, &domain.FavoriteEvent{}, &domain.SubscriptionMatch{}, &domain.Subscription{}} {
		if err := tx.Delete(model, "user_id=?", user).Error; err != nil {
			return err
		}
	}
	if err := tx.Model(&domain.WaitEntry{}).Where("user_id=?", user).Updates(map[string]any{"skills": nil, "role": ""}).Error; err != nil {
		return err
	}
	if err := tx.Delete(&domain.TeamCard{}, "user_id=?", user).Error; err != nil {
		return err
	}
	if err := tx.Model(&domain.Invitation{}).Where("owner_id=? OR user_id=?", user, user).Updates(map[string]any{"message": "", "role": ""}).Error; err != nil {
		return err
	}
	if err := tx.Where("user_id=?", user).Delete(&domain.RecruitmentTemplate{}).Error; err != nil {
		return err
	}
	if err := tx.Where("user_id=?", user).Delete(&domain.ResumeIntent{}).Error; err != nil {
		return err
	}
	if err := tx.Where("user_id=?", user).Delete(&domain.Draft{}).Error; err != nil {
		return err
	}
	if err := tx.Delete(&domain.Idempotency{}, "actor=?", "student:"+shared.Number(user)).Error; err != nil {
		return err
	}
	if err := tx.Model(&domain.Application{}).Where("user_id=?", user).Updates(map[string]any{"message": "", "reason": "", "intended_role": ""}).Error; err != nil {
		return err
	}
	return tx.Model(&domain.Membership{}).Where("user_id=?", user).Update("exit_reason", "").Error
}

func (s *Service) PurgeExpired(tx *gorm.DB, at time.Time) error {
	for _, model := range []any{&domain.SubscriptionMatch{}, &domain.FavoriteEvent{}} {
		if err := tx.Delete(model, "created_at<?", at.AddDate(0, 0, -90)).Error; err != nil {
			return err
		}
	}
	if err := tx.Where("expires_at<=?", at).Delete(&domain.ResumeIntent{}).Error; err != nil {
		return err
	}
	if err := tx.Where("created_at<?", at.AddDate(0, 0, -7)).Delete(&domain.Idempotency{}).Error; err != nil {
		return err
	}
	var rows []domain.Recruitment
	if err := tx.Where("activity_status IN ('ENDED','CANCELLED') AND updated_at<?", at.AddDate(-1, 0, 0)).Order("id").Limit(50).Find(&rows).Error; err != nil {
		return err
	}
	for _, r := range rows {
		open, err := s.Governance.HasOpenReports(tx, r.ID)
		if err != nil {
			return err
		}
		if open {
			continue
		}
		if err := s.Asset.ReleaseRecruitmentAssets(tx, r.ID, at); err != nil {
			return err
		}
		for _, model := range []any{&domain.Attendance{}, &domain.StartReminder{}} {
			if err := tx.Delete(model, "occurrence_id IN (SELECT id FROM occurrences WHERE recruitment_id=?)", r.ID).Error; err != nil {
				return err
			}
		}
		if err := tx.Delete(&domain.Occurrence{}, "recruitment_id=?", r.ID).Error; err != nil {
			return err
		}
		for _, model := range []any{&domain.Favorite{}, &domain.WaitEntry{}, &domain.WaitPrompt{}, &domain.Invitation{}, &domain.Application{}, &domain.Membership{}, &domain.Transfer{}, &domain.Contact{}} {
			if err := tx.Where("recruitment_id=?", r.ID).Delete(model).Error; err != nil {
				return err
			}
		}
		if err := tx.Delete(&r).Error; err != nil {
			return err
		}
	}
	return nil
}
