package infrastructure

import (
	"time"

	"csu-teamup/internal/modules/notification/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

const pendingActions = `
(
 (notifications.type='APPLICATION_PENDING' AND EXISTS (
    SELECT 1 FROM applications a JOIN recruitments r ON r.id=a.recruitment_id
    WHERE a.id=notifications.reference AND a.status='PENDING' AND r.owner_id=notifications.user_id AND
          r.activity_status='ACTIVE' AND r.recruit_status<>'CLOSED' AND r.moderation_status='NORMAL' AND r.deadline > NOW()
 )) OR
 (notifications.type IN ('WAITLIST_OFFER','WAITLIST_CHOOSE','WAITLIST_RECONFIRM','WAITLIST_ASK') AND EXISTS (
    SELECT 1 FROM wait_tasks w WHERE w.kind=notifications.type AND w.reference=notifications.reference AND w.user_id=notifications.user_id
 )) OR
 (notifications.type='INVITATION_PENDING' AND EXISTS (
    SELECT 1 FROM active_invitations i WHERE i.id=notifications.reference AND i.user_id=notifications.user_id
 )) OR
 (notifications.type='TRANSFER_PENDING' AND EXISTS (
    SELECT 1 FROM transfers t JOIN recruitments r ON r.id=t.recruitment_id
    WHERE t.id=notifications.reference AND t.to_user=notifications.user_id AND t.status='PENDING' AND t.expires_at>NOW()
       AND r.activity_status='ACTIVE' AND r.moderation_status='NORMAL'
 ))
)
`

func List(db *gorm.DB, user shared.ID, filter string, limit, offset int) ([]domain.NotificationView, error) {
	q := db.Model(&domain.Notification{}).Select("notifications.*, "+pendingActions+" AS action_pending").Where("user_id=?", user)
	switch filter {
	case "unread":
		q = q.Where("read_at IS NULL")
	case "pending":
		q = q.Where(pendingActions)
	}
	out := make([]domain.NotificationView, 0)
	err := q.Order("id DESC").Limit(limit).Offset(offset).Scan(&out).Error
	return out, err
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
