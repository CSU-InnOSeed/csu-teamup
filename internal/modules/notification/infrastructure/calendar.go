package infrastructure

import (
	"csu-teamup/internal/modules/notification/domain"
	"csu-teamup/internal/shared"
	"fmt"
	"gorm.io/gorm"
	"time"
)

// Resolve the current venue only while the recipient is still in the team.
// Never attach the members' meeting note to a notice.
func calendarSummaries(db *gorm.DB, user shared.ID, out []domain.NotificationView) error {
	var ids []shared.ID
	var indices []int
	for i, v := range out {
		if shared.OneOf(v.Type, "OCCURRENCE_MOVED", "ACTIVITY_START", "OCCURRENCE_CHANGED", "OCCURRENCE_RESPONSE") {
			ids = append(ids, v.Reference)
			indices = append(indices, i)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	var places []struct {
		ID                           shared.ID
		StartAt                      time.Time
		Location, PreviousLocation   string
		ChangedCount, UnchangedCount int
	}
	if err := db.Table("occurrences o").Select("o.id,o.start_at,o.location,o.previous_location,o.changed_count,o.unchanged_count").
		Joins("JOIN recruitments r ON r.id=o.recruitment_id AND r.activity_status='ACTIVE' AND r.moderation_status='NORMAL'").
		Joins("JOIN memberships m ON m.recruitment_id=r.id AND m.user_id=? AND m.left_at IS NULL AND m.joined_at<o.end_at", user).
		Where("o.id IN ? AND o.status='SCHEDULED'", ids).Scan(&places).Error; err != nil {
		return err
	}
	for _, i := range indices {
		v := out[i]
		for _, p := range places {
			if p.ID != v.Reference {
				continue
			}
			when := p.StartAt.In(shared.Shanghai()).Format("1 月 2 日 15:04")
			out[i].PlaceSummary = when + " · " + p.Location
			if v.Type == "OCCURRENCE_MOVED" && p.PreviousLocation != "" {
				out[i].PlaceSummary = when + " 改到" + p.Location + "，原" + p.PreviousLocation
				if p.ChangedCount > 1 {
					out[i].PlaceSummary += fmt.Sprintf("，共调整 %d 场", p.ChangedCount)
				}
				if p.UnchangedCount > 0 {
					out[i].PlaceSummary += fmt.Sprintf("，其余 %d 场不变", p.UnchangedCount)
				}
			}
		}
	}
	return nil
}
