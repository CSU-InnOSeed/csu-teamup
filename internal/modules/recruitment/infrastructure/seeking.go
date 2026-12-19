package infrastructure

import "gorm.io/gorm"

// Keep the original invitation scope for cards. A post grants permission
// independently, only while that exact post is open and visible.
func MigrateSeeking(tx *gorm.DB) error {
	for _, statement := range []string{
		`ALTER TABLE recruitments ADD COLUMN IF NOT EXISTS seeking boolean NOT NULL DEFAULT false, ADD COLUMN IF NOT EXISTS linked_card boolean NOT NULL DEFAULT false`,
		`ALTER TABLE invitations ADD COLUMN IF NOT EXISTS source_id bigint NOT NULL DEFAULT 0`,
		`ALTER TABLE subscriptions ADD COLUMN IF NOT EXISTS seeking boolean NOT NULL DEFAULT false`,
		`ALTER TABLE discovery_resumes ADD COLUMN IF NOT EXISTS seeking boolean NOT NULL DEFAULT false`,
		`UPDATE recruitments SET category='OTHER' WHERE category='INTEREST'`,
		`UPDATE subscriptions SET category='OTHER', review_required=true,version=version+1 WHERE category='INTEREST'`,
		`UPDATE discovery_resumes SET category='OTHER' WHERE category='INTEREST'`,
		`UPDATE team_cards SET categories=(categories-'INTEREST') || CASE WHEN jsonb_exists(categories,'OTHER') THEN '[]'::jsonb ELSE '["OTHER"]'::jsonb END WHERE jsonb_exists(categories,'INTEREST')`,
		`DELETE FROM categories WHERE code='INTEREST'`,
		`CREATE INDEX IF NOT EXISTS seeking_by_owner ON recruitments(owner_id,deadline) WHERE seeking`,
		`CREATE OR REPLACE VIEW visible_seekers AS
 SELECT r.id AS source_id,r.owner_id AS user_id,v.user_id AS viewer_id
 FROM recruitments r JOIN active_students p ON p.user_id=r.owner_id AND p.verification_id=r.verification_id
 JOIN active_students v ON v.user_id<>p.user_id
 WHERE r.seeking AND r.category='COMPETITION' AND r.activity_status='ACTIVE' AND r.moderation_status='NORMAL'
 AND r.recruit_status='OPEN' AND r.deadline>statement_timestamp()
 AND (r.visibility='PUBLIC' OR (r.visibility='SCHOOL' AND r.school_id=v.school_id) OR (r.visibility='CITY' AND r.city_id=v.city_id))
 AND NOT EXISTS(SELECT 1 FROM chat_blocks b WHERE (b.blocker_id,b.blocked_id) IN ((r.owner_id,v.user_id),(v.user_id,r.owner_id)))`,
		`CREATE OR REPLACE VIEW active_invitations AS
 SELECT x.id,x.user_id,x.owner_id,x.recruitment_id,r.recruit_status
 FROM invitations x JOIN active_students v ON v.user_id=x.user_id
 JOIN recruitments r ON r.id=x.recruitment_id AND r.owner_id=x.owner_id
 WHERE NOT r.seeking AND (
 (x.source_id=0 AND EXISTS(SELECT 1 FROM visible_team_cards c WHERE c.user_id=x.user_id AND c.viewer_id=x.owner_id))
 OR (x.source_id<>0 AND r.category='COMPETITION' AND EXISTS(SELECT 1 FROM visible_seekers p WHERE p.source_id=x.source_id AND p.user_id=x.user_id AND p.viewer_id=x.owner_id)))
 AND x.status='PENDING' AND x.expires_at>statement_timestamp()
 AND r.moderation_status='NORMAL' AND r.activity_status='ACTIVE' AND r.recruit_status<>'CLOSED' AND r.deadline>statement_timestamp()
 AND (r.visibility='PUBLIC' OR (r.visibility='SCHOOL' AND r.school_id=v.school_id) OR (r.visibility='CITY' AND r.city_id=v.city_id))
 AND NOT EXISTS(SELECT 1 FROM memberships m WHERE m.recruitment_id=r.id AND m.user_id=x.user_id AND (m.removed OR m.left_at IS NULL))`,
	} {
		if err := tx.Exec(statement).Error; err != nil {
			return err
		}
	}
	return nil
}
