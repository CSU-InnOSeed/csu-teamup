package infrastructure

import (
	"time"

	"csu-teamup/internal/modules/notification/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

func List(db *gorm.DB, user shared.ID, filter string, limit, offset int) ([]domain.NotificationView, error) {
	if filter == "pending" || filter == "responses" {
		return listTasks(db, user, limit, offset, filter == "responses")
	}
	out := make([]domain.NotificationView, 0)
	err := db.Raw(`WITH history AS (
   SELECT * FROM notifications WHERE user_id=? AND (NOT ? OR read_at IS NULL)
   ORDER BY id DESC LIMIT ? OFFSET ?
 )
 SELECT h.*, EXISTS(SELECT 1 FROM actionable_tasks t
   WHERE t.user_id=h.user_id AND t.reference=h.reference AND h.id=(SELECT id FROM (`+latestNotice+`) AS matching)
 ) AS action_pending FROM history h ORDER BY h.id DESC`, user, filter == "unread", limit, offset).Scan(&out).Error
	if err != nil {
		return nil, err
	}
	if err := admissionSummaries(db, user, out); err != nil {
		return nil, err
	}
	return out, calendarSummaries(db, user, out)
}

func CountUnread(db *gorm.DB, user shared.ID) (int64, error) {
	var count int64
	err := db.Model(&domain.Notification{}).Where("user_id=? AND read_at IS NULL", user).Count(&count).Error
	return count, err
}

func MarkRead(db *gorm.DB, user, id shared.ID, at time.Time) error {
	q := db.Model(&domain.Notification{}).Where("user_id=? AND read_at IS NULL", user)
	if id != 0 {
		q = q.Where("id=?", id)
	}
	result := q.Update("read_at", at)
	if result.Error != nil {
		return result.Error
	}
	if id != 0 && result.RowsAffected == 0 {
		var n domain.Notification
		return storage.Missing(db.Take(&n, "user_id=? AND id=?", user, id).Error)
	}
	return nil
}
