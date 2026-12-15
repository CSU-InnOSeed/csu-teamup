package application

import (
	"time"

	"csu-teamup/internal/modules/recruitment/domain"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

// Count vacant seats, not offers. Several people may decline the same seat.
// The team row is already locked and the allocation has finished. No student
// identifiers or offer tokens are retained in the observation.
func (s *Service) observeVacancies(tx *gorm.DB, r domain.Recruitment) error {
	var ids []shared.ID
	if err := tx.Table("wait_vacancies").Where("recruitment_id=? AND closed_at IS NULL", r.ID).Order("id").Pluck("id", &ids).Error; err != nil {
		return err
	}
	slots := max(0, r.Capacity-r.MemberCount-r.ExternalCount)
	now := shared.Now()
	if r.ActivityStatus != "ACTIVE" || r.RecruitStatus == "CLOSED" || r.ModerationStatus != "NORMAL" || !now.Before(r.Deadline) {
		slots = 0
	}
	if slots > 0 {
		var waiting bool
		if err := tx.Raw("SELECT EXISTS(SELECT 1 FROM wait_entries WHERE recruitment_id=? AND "+activeWait+")", r.ID).Scan(&waiting).Error; err != nil {
			return err
		}
		if !waiting {
			slots = 0
		} else if r.RecruitStatus != "OPEN" {
			slots = min(len(ids), slots)
		}
	}
	if len(ids) > slots {
		return tx.Table("wait_vacancies").Where("id IN ?", ids[:len(ids)-slots]).Update("closed_at", now).Error
	}
	if len(ids) == slots {
		return nil
	}
	rows := make([]map[string]any, 0, slots-len(ids))
	for n := len(ids); n < slots; n++ {
		rows = append(rows, map[string]any{"id": s.ID(), "recruitment_id": r.ID, "mode": r.JoinMode, "created_at": now})
	}
	return tx.Table("wait_vacancies").Create(&rows).Error
}

func filledByWaiter(tx *gorm.DB, team shared.ID, at time.Time) error {
	return tx.Exec(`UPDATE wait_vacancies SET closed_at=?,filled=true
 WHERE id=(SELECT id FROM wait_vacancies WHERE recruitment_id=? AND closed_at IS NULL ORDER BY id LIMIT 1)`, at, team).Error
}
