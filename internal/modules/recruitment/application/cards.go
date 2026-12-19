package application

import (
	"context"
	"errors"
	"strings"
	"time"

	accountdomain "csu-teamup/internal/modules/account/domain"
	assetdomain "csu-teamup/internal/modules/asset/domain"
	campusdomain "csu-teamup/internal/modules/campus/domain"
	"csu-teamup/internal/modules/recruitment/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

type CardInput struct {
	domain.CardFields
	Version int    `json:"version"`
	Scope   string `json:"scope"`
	Action  string `json:"action"`
}

// The public shape deliberately omits unrelated profile fields and publication settings.
type CardView struct {
	domain.CardFields
	UserID   shared.ID `json:"user_id,string"`
	Nickname string    `json:"nickname"`
	Avatar   bool      `json:"avatar"`
	School   string    `json:"school"`
}

func (s *Service) MyCard(ctx context.Context, user shared.ID) (domain.TeamCard, error) {
	db := s.DB.WithContext(ctx)
	var c domain.TeamCard
	err := db.Take(&c, "user_id=?", user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.TeamCard{UserID: user, Scope: "SCHOOL"}, nil
	}
	if err != nil {
		return c, err
	}
	if c.Enabled {
		i, err := s.Campus.Identity(db, user)
		if err != nil {
			return c, err
		}
		t := shared.Now()
		c.Enabled = i.Valid(t) && i.VerificationID == c.VerificationID && c.ExpiresAt != nil && c.ExpiresAt.After(t)
	}
	return c, nil
}

func (s *Service) SaveCard(ctx context.Context, actor accountdomain.Principal, in CardInput) (domain.TeamCard, error) {
	var c domain.TeamCard
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(storage.IdentityWriteLock).Error; err != nil {
			return err
		}
		if err := s.Account.RequireSession(tx, actor); err != nil {
			return err
		}
		user := actor.ID
		err := tx.Take(&c, "user_id=?", user).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if c.Version != in.Version {
			return shared.ErrVersion
		}
		if !shared.OneOf(in.Action, "DRAFT", "CLOSE", "PUBLISH", "UPDATE", "RENEW") {
			return shared.ErrInvalid
		}
		// Close expired invitations before a later opt-in can make this student visible again.
		pending := "user_id=? AND NOT EXISTS(SELECT 1 FROM active_invitations a WHERE a.id=invitations.id)"
		if err := expireInvites(tx, pending, user); err != nil {
			return err
		}
		now := shared.Now()
		if in.Action == "CLOSE" {
			if c.UserID == 0 {
				return shared.ErrMissing
			}
			c.Enabled = false
		} else {
			if !shared.OneOf(in.Scope, "SCHOOL", "CITY") {
				return shared.ErrInvalid
			}
			publish := in.Action != "DRAFT"
			if err := in.CardFields.Validate(publish); err != nil {
				return err
			}
			if len(in.Categories) > 0 {
				var n int64
				if err := tx.Model(&campusdomain.Category{}).Where("enabled AND code IN ?", in.Categories).Count(&n).Error; err != nil {
					return err
				}
				if int(n) != len(in.Categories) {
					return shared.ErrInvalid
				}
			}
			if publish {
				i, err := s.Campus.RequireCampus(tx, user)
				if err != nil {
					return err
				}
				if in.Action == "UPDATE" {
					if !c.Enabled || c.VerificationID != i.VerificationID || c.ExpiresAt == nil || !now.Before(*c.ExpiresAt) {
						return shared.ErrState
					}
				} else {
					expiry := now.AddDate(0, 0, 30)
					c.ExpiresAt = &expiry
				}
				c.VerificationID = i.VerificationID
			}
			c.UserID, c.CardFields, c.Scope, c.Enabled = user, in.CardFields, in.Scope, publish
		}
		c.Version++
		if err := tx.Save(&c).Error; err != nil {
			return err
		}
		return expireInvites(tx, pending, user)
	})
	return c, err
}

type CardSearch struct {
	Category, Keyword, Role, Skill, College, Grade string
	Hours, Limit, Offset                           int
}

func visibleCard(db *gorm.DB, viewer, id shared.ID) (bool, error) {
	var ok bool
	err := db.Raw("SELECT EXISTS(SELECT 1 FROM visible_team_cards WHERE viewer_id=? AND user_id=?)", viewer, id).Scan(&ok).Error
	return ok, err
}

func (s *Service) Cards(ctx context.Context, viewer, id shared.ID, p CardSearch) ([]CardView, error) {
	db := s.DB.WithContext(ctx)
	if _, err := s.Campus.RequireCampus(db, viewer); err != nil {
		return nil, err
	}
	q := db.Table("team_cards c").Select("c.*,u.nickname,u.avatar_id>0 AS avatar,s.name AS school").
		Joins("JOIN visible_team_cards v ON v.user_id=c.user_id AND v.viewer_id=?", viewer).
		Joins("JOIN users u ON u.id=c.user_id JOIN schools s ON s.id=v.school_id")
	if id != 0 {
		q = q.Where("c.user_id=?", id)
	}
	if p.Category != "" {
		q = q.Where("jsonb_exists(c.categories,?)", p.Category)
	}
	if p.Hours < 0 || p.Hours > 168 {
		return nil, shared.ErrInvalid
	}
	if p.Hours > 0 {
		q = q.Where("c.hours>=?", p.Hours)
	}
	for col, v := range map[string]string{"c.role": p.Role, "c.college": p.College, "c.grade": p.Grade, "c.skills::text": p.Skill,
		"concat_ws(' ',c.project,c.role,c.goal,c.intro,c.college,c.grade,c.skills::text,u.nickname)": p.Keyword} {
		v = strings.TrimSpace(v)
		if !shared.ValidLength(v, 0, 60) {
			return nil, shared.ErrInvalid
		}
		if v != "" {
			q = q.Where("strpos(lower("+col+"),lower(?))>0", v)
		}
	}
	var result []CardView
	err := q.Order("c.updated_at DESC,c.user_id DESC").Offset(p.Offset).Limit(p.Limit).Find(&result).Error
	return result, err
}

func (s *Service) Card(ctx context.Context, viewer, id shared.ID) (CardView, error) {
	rows, err := s.Cards(ctx, viewer, id, CardSearch{Limit: 1})
	if err != nil {
		return CardView{}, err
	}
	if len(rows) == 0 {
		return CardView{}, shared.ErrMissing
	}
	return rows[0], nil
}

func (s *Service) CardAvatar(ctx context.Context, viewer, id shared.ID) (assetdomain.File, error) {
	var a assetdomain.Asset
	err := s.DB.WithContext(ctx).Model(&a).Joins("JOIN users u ON u.avatar_id=assets.id AND u.id=assets.owner_id").
		Joins("JOIN visible_team_cards v ON v.user_id=u.id AND v.viewer_id=?", viewer).
		Where("u.id=? AND assets.ready AND assets.purpose=? AND (assets.delete_after IS NULL OR assets.delete_after>?)", id, assetdomain.AssetAvatar, shared.Now()).Take(&a).Error
	if err != nil {
		return assetdomain.File{}, storage.Missing(err)
	}
	return s.Asset.FetchAsset(ctx, a)
}

func disableCard(tx *gorm.DB, user shared.ID) error {
	if err := expireInvites(tx, "user_id=? OR owner_id=?", user, user); err != nil {
		return err
	}
	return tx.Model(&domain.TeamCard{}).Where("user_id=? AND enabled", user).Updates(map[string]any{"enabled": false, "version": gorm.Expr("version+1")}).Error
}

func (s *Service) MayBlock(tx *gorm.DB, user, peer shared.ID) (bool, error) {
	var ok bool
	err := tx.Raw(`SELECT EXISTS(SELECT 1 FROM invitations WHERE (owner_id,user_id) IN ((?,?),(?,?)))
 OR EXISTS(SELECT 1 FROM eligible_waiters WHERE (owner_id,user_id) IN ((?,?),(?,?)))
 OR EXISTS(SELECT 1 FROM visible_team_cards WHERE viewer_id=? AND user_id=?)
 OR EXISTS(SELECT 1 FROM visible_seekers WHERE viewer_id=? AND user_id=?)
 OR EXISTS(SELECT 1 FROM chat_blocks WHERE blocker_id=? AND blocked_id=?)`, user, peer, peer, user, user, peer, peer, user, user, peer, user, peer, user, peer).Scan(&ok).Error
	return ok, err
}

func (s *Service) OnBlock(tx *gorm.DB, user, peer shared.ID) error {
	if err := tx.Model(&domain.RoleOffer{}).Where("status='PENDING' AND (owner_id,user_id) IN ((?,?),(?,?))", user, peer, peer, user).
		Updates(map[string]any{"status": "INVALIDATED", "decided_at": shared.Now()}).Error; err != nil {
		return err
	}
	if err := s.refreshWaiters(tx, user, peer); err != nil {
		return err
	}
	return expireInvites(tx, "(owner_id,user_id) IN ((?,?),(?,?))", user, peer, peer, user)
}

func inviteExpiry(deadline, now time.Time) time.Time {
	expiry := now.Add(48 * time.Hour)
	if deadline.Before(expiry) {
		return deadline
	}
	return expiry
}
