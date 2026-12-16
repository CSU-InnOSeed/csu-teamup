package infrastructure

import (
	"csu-teamup/internal/modules/notification/domain"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

// The underlying business object determines who can act and until when.
// Reading a notice, resending it or deleting a stale version never creates a task.
func MigrateTasks(tx *gorm.DB) error {
	if err := tx.Exec(`CREATE INDEX IF NOT EXISTS notice_by_action ON notifications(user_id,reference,type,id DESC)`).Error; err != nil {
		return err
	}
	return tx.Exec(`CREATE OR REPLACE VIEW actionable_tasks AS
 SELECT CASE WHEN a.reconfirm THEN a.user_id ELSE r.owner_id END AS user_id,
 CASE WHEN a.reconfirm THEN 'APPLICATION_RECONFIRM' ELSE 'APPLICATION_PENDING' END AS kind,
 a.id AS reference,r.id AS recruitment_id,r.deadline AS due_at,a.created_at,false AS held
 FROM applications a JOIN recruitments r ON r.id=a.recruitment_id
 JOIN active_students captain ON captain.user_id=r.owner_id
 WHERE a.status='PENDING' AND r.recruit_status='OPEN' AND r.deadline>statement_timestamp()
 AND r.activity_status='ACTIVE' AND r.moderation_status='NORMAL'
 AND (NOT a.reconfirm OR EXISTS (
   SELECT 1 FROM active_students student WHERE student.user_id=a.user_id
     AND (r.visibility='PUBLIC' OR r.visibility='SCHOOL' AND r.school_id=student.school_id
       OR r.visibility='CITY' AND r.city_id=student.city_id)
     AND NOT EXISTS(SELECT 1 FROM memberships m WHERE m.user_id=a.user_id AND m.recruitment_id=r.id AND m.removed)
 ))
 AND NOT EXISTS (SELECT 1 FROM active_role_offers o WHERE o.application_id=a.id)
 UNION ALL
 SELECT t.user_id,t.kind,t.reference,t.recruitment_id,LEAST(w.expires_at,r.deadline),
 COALESCE(w.offered_at,w.created_at,p.created_at,a.created_at),t.kind='WAITLIST_OFFER'
 FROM wait_tasks t JOIN recruitments r ON r.id=t.recruitment_id
 LEFT JOIN wait_entries w ON w.action_id=t.reference AND t.kind IN ('WAITLIST_OFFER','WAITLIST_RECONFIRM')
 LEFT JOIN wait_prompts p ON p.id=t.reference AND t.kind='WAITLIST_CHOOSE'
 LEFT JOIN applications a ON a.id=t.reference AND t.kind='WAITLIST_ASK' AND NOT a.reconfirm
 WHERE (t.kind<>'WAITLIST_ASK' OR a.id IS NOT NULL AND NOT EXISTS (
   SELECT 1 FROM active_role_offers o WHERE o.application_id=a.id
 )) AND LEAST(w.expires_at,r.deadline)>statement_timestamp()
 UNION ALL
 SELECT i.user_id,'INVITATION_PENDING',i.id,r.id,LEAST(x.expires_at,r.deadline),x.created_at,false
 FROM active_invitations i JOIN invitations x ON x.id=i.id JOIN recruitments r ON r.id=i.recruitment_id
 WHERE i.recruit_status='OPEN'
 UNION ALL
 SELECT t.to_user,'TRANSFER_PENDING',t.id,r.id,t.expires_at,
 (SELECT min(n.created_at) FROM notifications n WHERE n.user_id=t.to_user AND n.reference=t.id AND n.type='TRANSFER_PENDING'),false
 FROM transfers t JOIN recruitments r ON r.id=t.recruitment_id
 WHERE t.status='PENDING' AND t.expires_at>statement_timestamp() AND r.owner_id=t.from_user
 AND r.activity_status='ACTIVE' AND r.moderation_status='NORMAL'
 UNION ALL
 SELECT o.user_id,'ROLE_OFFER',o.id,r.id,
 CASE WHEN o.application_id<>0 THEN LEAST(o.expires_at,r.deadline) ELSE o.expires_at END,o.created_at,false
 FROM active_role_offers o JOIN recruitments r ON r.id=o.recruitment_id
 WHERE o.application_id=0 OR r.recruit_status='OPEN'
 UNION ALL
 SELECT m.user_id,'OCCURRENCE_RESPONSE',o.id,r.id,o.start_at,GREATEST(m.joined_at,o.updated_at),false
 FROM memberships m JOIN recruitments r ON r.id=m.recruitment_id JOIN occurrences o ON o.recruitment_id=r.id
 LEFT JOIN attendances a ON a.membership_id=m.id AND a.occurrence_id=o.id AND a.schedule_version=o.version
 WHERE m.left_at IS NULL AND o.status='SCHEDULED' AND r.activity_status='ACTIVE' AND r.moderation_status='NORMAL'
 AND o.start_at>statement_timestamp() AND (o.start_at<=statement_timestamp()+interval '24 hours' OR (o.version>1 AND o.updated_at>=m.joined_at))
 AND COALESCE(a.status,'PENDING')='PENDING'`).Error
}

// Keep the latest matching notice as an optional link, including legacy fee alerts.
const latestNotice = `SELECT n.id,n.read_at,n.created_at,n.type FROM notifications n
 WHERE n.user_id=t.user_id AND n.reference=t.reference AND
 (n.type=t.kind OR (t.kind='APPLICATION_RECONFIRM' AND n.type='APPLICATION_FEE_CHANGED')
 OR (t.kind='INVITATION_PENDING' AND n.type='INVITATION_CHANGED')
 OR (t.kind='OCCURRENCE_RESPONSE' AND n.type IN ('OCCURRENCE_CHANGED','OCCURRENCE_MOVED','ACTIVITY_START')))
 ORDER BY n.id DESC LIMIT 1`

func listTasks(db *gorm.DB, user shared.ID, limit, offset int, calendarOnly bool) ([]domain.NotificationView, error) {
	out := make([]domain.NotificationView, 0)
	err := db.Raw(`WITH tasks AS (
 SELECT *,count(*) OVER () AS pending_total, count(*) OVER g AS group_size,
 row_number() OVER (g ORDER BY due_at,created_at,reference) AS seq
 FROM actionable_tasks WHERE user_id=?
 WINDOW g AS (PARTITION BY kind,CASE WHEN kind='APPLICATION_PENDING' THEN recruitment_id ELSE reference END)
 ), cards AS (
 SELECT *,count(*) OVER () AS group_total FROM tasks WHERE seq=1
 ), page AS (
 SELECT * FROM cards WHERE NOT ? OR kind='OCCURRENCE_RESPONSE'
 ORDER BY due_at,held DESC,created_at,reference,kind LIMIT ? OFFSET ?
 )
 SELECT COALESCE(n.id,t.reference) AS id,n.read_at, n.id IS NULL AS action_only,
 t.user_id,CASE WHEN n.type='APPLICATION_FEE_CHANGED' THEN n.type ELSE t.kind END AS type,
 t.reference,t.recruitment_id,COALESCE(t.created_at,n.created_at,statement_timestamp()) AS created_at,
 t.due_at,t.held,t.pending_total,t.group_size,t.group_total,statement_timestamp() AS server_time,true AS action_pending
 FROM page t LEFT JOIN LATERAL (`+latestNotice+`) n ON true
 ORDER BY t.due_at,t.held DESC,t.created_at,t.reference,t.kind`, user, calendarOnly, limit, offset).Scan(&out).Error
	if err != nil {
		return nil, err
	}
	return out, calendarSummaries(db, user, out)
}
