package infrastructure

import (
	"csu-teamup/internal/modules/recruitment/domain"
	"gorm.io/gorm"
)

// The same live predicates govern the inbox, stale links, mail and admissions.
// A paused team retains its pending invitations but cannot accept them.
func MigrateInvitations(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&domain.TeamCard{}, &domain.Invitation{}); err != nil {
		return err
	}
	for _, ddl := range []string{
		`CREATE UNIQUE INDEX IF NOT EXISTS invitations_pending ON invitations(recruitment_id,user_id) WHERE status='PENDING'`,
		`CREATE OR REPLACE VIEW active_students AS
 SELECT i.user_id,i.school_id,i.city_id,i.verification_id
 FROM identities i JOIN users u ON u.id=i.user_id
 WHERE i.revoked_at IS NULL AND i.valid_until>statement_timestamp() AND u.status='ACTIVE'`,
		`CREATE OR REPLACE VIEW visible_team_cards AS
 SELECT c.user_id,v.user_id AS viewer_id,p.school_id,p.city_id
 FROM team_cards c JOIN active_students p ON p.user_id=c.user_id AND p.verification_id=c.verification_id
 JOIN active_students v ON v.user_id<>p.user_id AND
 ((c.scope='SCHOOL' AND p.school_id=v.school_id) OR (c.scope='CITY' AND p.city_id=v.city_id))
 WHERE c.enabled AND c.expires_at>statement_timestamp()
 AND NOT EXISTS(SELECT 1 FROM chat_blocks b WHERE (b.blocker_id,b.blocked_id) IN ((c.user_id,v.user_id),(v.user_id,c.user_id)))`,
		`CREATE OR REPLACE VIEW active_invitations AS
 SELECT x.id,x.user_id,x.owner_id,x.recruitment_id,r.recruit_status
 FROM invitations x JOIN visible_team_cards v ON v.user_id=x.user_id AND v.viewer_id=x.owner_id
 JOIN recruitments r ON r.id=x.recruitment_id AND r.owner_id=x.owner_id
 WHERE x.status='PENDING' AND x.expires_at>statement_timestamp()
 AND r.moderation_status='NORMAL' AND r.activity_status='ACTIVE' AND r.recruit_status<>'CLOSED' AND r.deadline>statement_timestamp()
 AND (r.visibility='PUBLIC' OR (r.visibility='SCHOOL' AND r.school_id=v.school_id) OR (r.visibility='CITY' AND r.city_id=v.city_id))
 AND NOT EXISTS(SELECT 1 FROM memberships m WHERE m.recruitment_id=r.id AND m.user_id=x.user_id AND (m.removed OR m.left_at IS NULL))`,
	} {
		if err := tx.Exec(ddl).Error; err != nil {
			return err
		}
	}
	return nil
}
