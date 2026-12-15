package infrastructure

import (
	"csu-teamup/internal/modules/recruitment/domain"
	"gorm.io/gorm"
)

// A direct queue has priority even between a hold expiring and the next job.
// Both discovery and admission commands consume this same availability view.
func MigrateWaitlists(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&domain.WaitEntry{}, &domain.WaitPrompt{}, &domain.Application{}); err != nil {
		return err
	}
	for _, ddl := range []string{
		`CREATE UNIQUE INDEX IF NOT EXISTS wait_one_active ON wait_entries(recruitment_id,user_id) WHERE status IN ('WAITING','OFFERED','RECONFIRM')`,
		`CREATE INDEX IF NOT EXISTS wait_order ON wait_entries(recruitment_id,created_at,id) WHERE status IN ('WAITING','OFFERED','RECONFIRM')`,
		`CREATE INDEX IF NOT EXISTS wait_action ON wait_entries(action_id) WHERE action_id<>0`,
		`CREATE OR REPLACE VIEW eligible_waiters AS
 SELECT w.id,w.user_id,w.recruitment_id,w.status,w.action_id,w.created_at,r.owner_id,r.join_mode,
  r.recruit_status='OPEN' AND EXISTS(SELECT 1 FROM active_students own WHERE own.user_id=r.owner_id) AS running
 FROM wait_entries w JOIN recruitments r ON r.id=w.recruitment_id JOIN active_students i ON i.user_id=w.user_id
 WHERE w.status IN ('WAITING','OFFERED','RECONFIRM') AND (w.status<>'OFFERED' OR w.expires_at>statement_timestamp())
 AND r.activity_status='ACTIVE' AND r.moderation_status='NORMAL' AND r.recruit_status<>'CLOSED' AND r.deadline>statement_timestamp()
 AND (r.visibility='PUBLIC' OR r.visibility='SCHOOL' AND r.school_id=i.school_id OR r.visibility='CITY' AND r.city_id=i.city_id)
 AND NOT EXISTS(SELECT 1 FROM memberships m WHERE m.recruitment_id=r.id AND m.user_id=w.user_id AND (m.left_at IS NULL OR m.removed))
 AND NOT EXISTS(SELECT 1 FROM applications a WHERE a.recruitment_id=r.id AND a.user_id=w.user_id AND a.status='REJECTED')
 AND NOT EXISTS(SELECT 1 FROM chat_blocks b WHERE (b.blocker_id,b.blocked_id) IN ((r.owner_id,w.user_id),(w.user_id,r.owner_id)))`,
		`CREATE OR REPLACE VIEW team_availability AS
 SELECT r.id,
 LEAST(r.capacity-r.member_count-r.external_count,q.priority)::int AS reserved,
 GREATEST(0,r.capacity-r.member_count-r.external_count-q.priority)::int AS remaining
 FROM recruitments r CROSS JOIN LATERAL (
 SELECT count(*) AS priority FROM eligible_waiters w WHERE w.recruitment_id=r.id AND w.running
 AND (w.status='OFFERED' OR (r.join_mode='DIRECT' AND w.status='WAITING'))
 ) q`,
		`CREATE OR REPLACE VIEW wait_tasks AS
 SELECT CASE WHEN w.status='OFFERED' THEN 'WAITLIST_OFFER' ELSE 'WAITLIST_RECONFIRM' END AS kind,w.user_id,w.action_id AS reference,w.recruitment_id
 FROM eligible_waiters w WHERE w.status IN ('OFFERED','RECONFIRM') AND w.running
 UNION ALL
 SELECT 'WAITLIST_CHOOSE',p.owner_id,p.id,p.recruitment_id FROM wait_prompts p
 JOIN team_availability a ON a.id=p.recruitment_id AND a.remaining>0
 WHERE EXISTS(SELECT 1 FROM eligible_waiters w WHERE w.recruitment_id=p.recruitment_id AND w.owner_id=p.owner_id AND w.running AND w.status='WAITING')
 UNION ALL
 SELECT 'WAITLIST_ASK',a.user_id,a.id,a.recruitment_id FROM applications a JOIN recruitments r ON r.id=a.recruitment_id
 JOIN team_availability v ON v.id=a.recruitment_id AND v.remaining=0
 JOIN active_students i ON i.user_id=a.user_id
 WHERE a.wait_request='ASKED' AND a.status='PENDING' AND r.recruit_status='OPEN'
 AND r.moderation_status='NORMAL' AND r.activity_status='ACTIVE' AND r.deadline>statement_timestamp()
 AND EXISTS(SELECT 1 FROM active_students own WHERE own.user_id=r.owner_id)
 AND (r.visibility='PUBLIC' OR r.visibility='SCHOOL' AND i.school_id=r.school_id OR r.visibility='CITY' AND i.city_id=r.city_id)
 AND NOT EXISTS(SELECT 1 FROM chat_blocks b WHERE (b.blocker_id,b.blocked_id) IN ((a.user_id,r.owner_id),(r.owner_id,a.user_id)))`,
	} {
		if err := tx.Exec(ddl).Error; err != nil {
			return err
		}
	}
	return nil
}
