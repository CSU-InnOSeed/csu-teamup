package infrastructure

import (
	"csu-teamup/internal/modules/notification/domain"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

// Only the membership that received the notice may see its original diff.
// A later edit or rejoin must not replace or revive an earlier notice.
func admissionSummaries(db *gorm.DB, user shared.ID, out []domain.NotificationView) error {
	index := make(map[shared.ID]int)
	var ids []shared.ID
	for i, n := range out {
		if shared.OneOf(n.Type, "RECRUITMENT_CHANGED", "ACTIVITY_RESCHEDULED") {
			index[n.ID] = i
			ids = append(ids, n.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	var changes []struct {
		ID      shared.ID
		Summary string
	}
	err := db.Raw(`SELECT n.id,v.snapshot->>'member_summary' AS summary
 FROM notifications n JOIN recruitments r ON r.id=n.recruitment_id
 JOIN admission_revisions v ON v.recruitment_id=r.id AND v.version=n.reference
 JOIN memberships m ON m.recruitment_id=r.id AND m.user_id=n.user_id
 WHERE n.id IN ? AND n.user_id=? AND m.left_at IS NULL AND m.joined_at<=v.created_at
 AND r.activity_status='ACTIVE' AND r.moderation_status='NORMAL'`, ids, user).Scan(&changes).Error
	if err != nil {
		return err
	}
	for _, change := range changes {
		out[index[change.ID]].TermsSummary = change.Summary
	}
	return nil
}
