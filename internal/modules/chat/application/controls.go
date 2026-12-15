package application

import (
	"context"

	accountdomain "csu-teamup/internal/modules/account/domain"
	"csu-teamup/internal/modules/chat/domain"
	notification "csu-teamup/internal/modules/notification/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type BlockedPeer struct {
	ID       shared.ID `json:"id,string"`
	Nickname string    `json:"nickname"`
}

func (s *Service) Preferences(ctx context.Context, user shared.ID) (domain.ChatPreference, error) {
	p := domain.ChatPreference{UserID: user, AllowStrangers: true}
	err := s.DB.WithContext(ctx).Where("user_id=?", user).Limit(1).Find(&p).Error
	return p, err
}

func (s *Service) SetPreferences(ctx context.Context, user shared.ID, allow bool) error {
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(storage.IdentityWriteLock).Error; err != nil {
			return err
		}
		if err := s.Account.RequireActive(tx, user); err != nil {
			return err
		}
		return tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&domain.ChatPreference{UserID: user, AllowStrangers: allow}).Error
	})
}

func (s *Service) BlockList(ctx context.Context, user shared.ID) ([]BlockedPeer, error) {
	items := []BlockedPeer{}
	err := s.DB.WithContext(ctx).Raw(`SELECT u.id,u.nickname FROM chat_blocks b JOIN users u ON u.id=b.blocked_id
 WHERE b.blocker_id=? ORDER BY b.created_at DESC`, user).Scan(&items).Error
	return items, err
}

func skipUnread(tx *gorm.DB) error {
	return tx.Model(&notification.MailTask{}).Where("kind='CHAT_UNREAD' AND status IN ('QUEUED','RETRY')").
		Updates(map[string]any{"status": "SKIPPED", "reason": "privacy"}).Error
}

func (s *Service) Block(ctx context.Context, user, peer shared.ID, blocked bool) error {
	if peer == 0 || peer == user {
		return shared.ErrInvalid
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Identity writes exclude team writes and chat sends until all holds are invalidated.
		if err := tx.Exec(storage.IdentityWriteLock).Error; err != nil {
			return err
		}
		if err := s.Account.RequireActive(tx, user); err != nil {
			return err
		}
		if !blocked {
			return tx.Where("blocker_id=? AND blocked_id=?", user, peer).Delete(&domain.ChatBlock{}).Error
		}
		a, b := domain.NormalizePair(user, peer)
		conversations := tx.Model(&domain.ChatConversation{}).Where("user_a_id=? AND user_b_id=?", a, b)
		var n int64
		if err := conversations.Count(&n).Error; err != nil {
			return err
		}
		if n == 0 {
			if s.MayBlock == nil {
				return shared.ErrMissing
			}
			ok, err := s.MayBlock(tx, user, peer)
			if err != nil {
				return err
			}
			if !ok {
				return shared.ErrMissing
			}
		}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&domain.ChatBlock{BlockerID: user, BlockedID: peer}).Error; err != nil {
			return err
		}
		if err := skipUnread(tx.Where("reference IN (?)", conversations.Select("id"))); err != nil {
			return err
		}
		if s.OnBlock != nil {
			return s.OnBlock(tx, user, peer)
		}
		return nil
	})
}

func (s *Service) Mute(ctx context.Context, user, id shared.ID, muted bool) error {
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var c domain.ChatConversation
		if err := storage.Lock(tx, &c, id); err != nil {
			return err
		}
		if !c.Participates(user) {
			return shared.ErrMissing
		}
		if err := tx.Model(&domain.ChatParticipant{}).Where("conversation_id=? AND user_id=?", id, user).Update("muted", muted).Error; err != nil {
			return err
		}
		if muted {
			return skipUnread(tx.Where("user_id=? AND reference=?", user, id))
		}
		return nil
	})
}

type relation struct {
	Mine      bool
	Other     bool
	Active    bool
	Strangers bool
	SameTeam  bool
	Pending   bool
	Visible   bool
}

// Exceptions are scoped to the current recruitment, even for an old thread.
func contact(tx *gorm.DB, from, to, recruitment shared.ID) (relation, error) {
	var v relation
	err := tx.Raw(`WITH pair AS (SELECT ?::bigint AS actor,?::bigint AS peer,?::bigint AS team)
 SELECT EXISTS(SELECT 1 FROM chat_blocks WHERE blocker_id=actor AND blocked_id=peer) AS mine,
 EXISTS(SELECT 1 FROM chat_blocks WHERE blocker_id=peer AND blocked_id=actor) AS other,
 EXISTS(SELECT 1 FROM users WHERE id=peer AND status='ACTIVE') AS active,
 COALESCE((SELECT allow_strangers FROM chat_preferences WHERE user_id=peer),true) AS strangers,
 (SELECT count(DISTINCT user_id) FROM memberships WHERE recruitment_id=team AND left_at IS NULL AND user_id IN (actor,peer))=2 AS same_team,
 EXISTS(SELECT 1 FROM applications a JOIN recruitments r ON r.id=a.recruitment_id
 WHERE r.id=team AND (r.owner_id,a.user_id) IN ((actor,peer),(peer,actor)) AND a.status='PENDING'
 AND r.deadline>? AND r.activity_status='ACTIVE' AND r.recruit_status<>'CLOSED' AND r.moderation_status='NORMAL') AS pending,
 EXISTS(SELECT 1 FROM recruitments r WHERE r.id=team AND (r.owner_id=peer OR
 (r.owner_id=actor AND EXISTS(SELECT 1 FROM applications a WHERE a.recruitment_id=team AND a.user_id=peer)))) AS visible
 FROM pair`, from, to, recruitment, shared.Now()).Scan(&v).Error
	return v, err
}
func (v relation) allowed() bool {
	return v.Active && !v.Mine && !v.Other && (v.Strangers || v.SameTeam || v.Pending)
}
func requireContact(tx *gorm.DB, from, to, recruitment shared.ID) error {
	r, err := contact(tx, from, to, recruitment)
	if err != nil {
		return err
	}
	if !r.allowed() {
		return shared.Problem(403, "chat_unavailable")
	}
	return nil
}
func (s *Service) decorate(db *gorm.DB, user shared.ID, v ConversationView) (ConversationView, error) {
	peer := v.ChatConversation.Peer(user)
	rel, err := contact(db, user, peer, v.RecruitmentID)
	if err != nil {
		return v, err
	}
	v.CanSend, v.BlockedByMe = rel.allowed(), rel.Mine
	v.CanViewProfile = v.RecruitmentTitle != "" && rel.Active && (rel.Visible || rel.SameTeam)
	if !v.CanViewProfile {
		v.Peer = accountdomain.Profile{ID: peer, Nickname: "组队同学"}
		return v, nil
	}
	v.Peer, err = s.Account.Profile(db, peer)
	return v, err
}
