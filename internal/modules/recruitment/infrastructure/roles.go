package infrastructure

import (
	"csu-teamup/internal/modules/recruitment/domain"
	"gorm.io/gorm"
)

// Existing free-text preferences are historical descriptions, never inferred
// assignments. Keep access and eligibility predicates live even between jobs.
func MigrateRoles(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&domain.RoleOffer{}); err != nil {
		return err
	}
	for _, ddl := range []string{
		`ALTER TABLE recruitments ADD COLUMN IF NOT EXISTS role_plan jsonb`,
		`ALTER TABLE applications ADD COLUMN IF NOT EXISTS role_id text NOT NULL DEFAULT '', ADD COLUMN IF NOT EXISTS flexible boolean NOT NULL DEFAULT false`,
		`ALTER TABLE memberships ADD COLUMN IF NOT EXISTS role_id text NOT NULL DEFAULT ''`,
		`ALTER TABLE invitations ADD COLUMN IF NOT EXISTS role_id text NOT NULL DEFAULT ''`,
		`ALTER TABLE wait_entries ADD COLUMN IF NOT EXISTS role_id text NOT NULL DEFAULT '', ADD COLUMN IF NOT EXISTS proposed_id text NOT NULL DEFAULT ''`,
		`CREATE UNIQUE INDEX IF NOT EXISTS role_offer_pending ON role_offers(recruitment_id,user_id) WHERE status='PENDING'`,
		`CREATE OR REPLACE VIEW active_role_offers AS
 SELECT o.* FROM role_offers o JOIN recruitments r ON r.id=o.recruitment_id AND r.owner_id=o.owner_id
 JOIN active_students u ON u.user_id=o.user_id JOIN active_students own ON own.user_id=o.owner_id
 WHERE o.status='PENDING' AND o.expires_at>statement_timestamp() AND r.terms_version=o.terms_version
 AND r.activity_status='ACTIVE' AND r.moderation_status='NORMAL'
 AND NOT EXISTS (SELECT 1 FROM chat_blocks b WHERE (b.blocker_id,b.blocked_id) IN ((o.owner_id,o.user_id),(o.user_id,o.owner_id)))
 AND (
  (o.application_id<>0 AND r.recruit_status<>'CLOSED' AND r.deadline>statement_timestamp()
   AND (r.visibility='PUBLIC' OR r.visibility='SCHOOL' AND u.school_id=r.school_id OR r.visibility='CITY' AND u.city_id=r.city_id)
   AND EXISTS(SELECT 1 FROM applications a WHERE a.id=o.application_id AND a.status='PENDING' AND a.flexible AND NOT a.reconfirm
              AND a.terms_version=o.terms_version AND a.role_id=o.from_id))
  OR (o.membership_id<>0 AND EXISTS(SELECT 1 FROM memberships m WHERE m.id=o.membership_id AND m.left_at IS NULL AND m.role_id=o.from_id))
 )`,
		// The general row also accounts for members who predate the plan. A
		// direct queue protects only matched seats after one hold has expired
		// but before the next maintenance pass issues the next offer.
		`CREATE OR REPLACE VIEW role_availability AS
 SELECT r.id recruitment_id, p.role_id, p.name, p.skills, p.target, p.external_count,
        m.members, COALESCE(m.owner,false) AS owner, w.offered,
        LEAST(w.priority,GREATEST(0,p.target-p.external_count-m.members))::int AS reserved,
        GREATEST(0,p.target-p.external_count-m.members-w.priority)::int AS remaining, p.position
 FROM recruitments r
 CROSS JOIN LATERAL (
  SELECT x->>'id' role_id, x->>'name' AS name, x->>'skills' skills, (x->>'target')::int target,
         (x->>'external_count')::int external_count, ord AS position
   FROM jsonb_array_elements(NULLIF(r.role_plan,'null'::jsonb)) WITH ORDINALITY a(x,ord)
  UNION ALL
  SELECT 'general','暂不分岗','',r.capacity-sum((x->>'target')::int)::int,
         r.external_count-sum((x->>'external_count')::int)::int, 101
   FROM jsonb_array_elements(NULLIF(r.role_plan,'null'::jsonb)) a(x) HAVING count(*)>0
 ) p
 CROSS JOIN LATERAL (
  SELECT count(*)::int members, bool_or(b.user_id=r.owner_id) AS owner FROM memberships b
  WHERE b.recruitment_id=r.id AND b.left_at IS NULL AND COALESCE(NULLIF(b.role_id,''),'general')=p.role_id
 ) m
 CROSS JOIN LATERAL (
  SELECT count(*) FILTER(WHERE e.status='OFFERED')::int offered, count(*)::int priority
  FROM eligible_waiters e JOIN wait_entries q ON q.id=e.id
  WHERE e.recruitment_id=r.id AND COALESCE(NULLIF(q.proposed_id,''),q.role_id)=p.role_id AND e.running
    AND (e.status='OFFERED' OR r.join_mode='DIRECT' AND e.status='WAITING')
 ) w`,
		`CREATE OR REPLACE VIEW team_availability AS
 SELECT r.id,
 LEAST(r.capacity-r.member_count-r.external_count,q.priority)::int AS reserved,
 GREATEST(0,r.capacity-r.member_count-r.external_count-q.priority)::int AS remaining
 FROM recruitments r CROSS JOIN LATERAL (
 SELECT CASE WHEN jsonb_array_length(NULLIF(r.role_plan,'null'::jsonb))>0 THEN
   (SELECT COALESCE(sum(a.reserved),0) FROM role_availability a WHERE a.recruitment_id=r.id)
 ELSE (SELECT count(*) FROM eligible_waiters w WHERE w.recruitment_id=r.id AND w.running
 AND (w.status='OFFERED' OR (r.join_mode='DIRECT' AND w.status='WAITING'))) END AS priority
 ) q`,
	} {
		if err := tx.Exec(ddl).Error; err != nil {
			return err
		}
	}
	return nil
}
