package application

import (
	"context"
	"errors"
	"strings"
	"time"

	accountdomain "csu-teamup/internal/modules/account/domain"
	"csu-teamup/internal/modules/governance/domain"
	recruitmentdomain "csu-teamup/internal/modules/recruitment/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

func (s *Service) Policy(db *gorm.DB) (domain.Policy, error) {
	var p domain.Policy
	err := db.Take(&p, "id=1").Error
	return p, err
}

func (s *Service) GetPolicy(ctx context.Context) (domain.Policy, error) {
	return s.Policy(s.DB.WithContext(ctx))
}

func (s *Service) UpdatePolicy(ctx context.Context, admin shared.ID, p domain.Policy) (domain.Policy, error) {
	if err := p.Validate(); err != nil {
		return domain.Policy{}, err
	}
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(storage.IdentityWriteLock).Error; err != nil {
			return err
		}
		old, err := s.Policy(tx)
		if err != nil {
			return err
		}
		if p.Version != old.Version {
			return shared.ErrVersion
		}
		p.ID = 1
		p.Version++
		if err := tx.Save(&p).Error; err != nil {
			return err
		}
		return s.Audit(tx, admin, "policy_updated", 1, "version="+shared.Number(int64(p.Version)))
	})
	return p, err
}

type AppealInput struct {
	Type     string    `json:"object_type"`
	ObjectID shared.ID `json:"object_id,string"`
	Message  string    `json:"message"`
}

func (s *Service) appealUser(ctx context.Context, p accountdomain.Proof, email *accountdomain.EmailProof) (shared.ID, error) {
	if email != nil && email.Email != "" {
		address, err := s.Account.ConsumeEmail(ctx, 0, *email, "appeal")
		if err != nil {
			return 0, err
		}
		var u accountdomain.User
		if err := s.DB.WithContext(ctx).Take(&u, "email=? AND status='DISABLED'", address).Error; err != nil {
			return 0, storage.Missing(err)
		}
		return u.ID, nil
	}
	phone, err := s.Account.ConsumeSMS(ctx, 0, p, "appeal")
	if err != nil {
		return 0, err
	}
	var u accountdomain.User
	if err := s.DB.WithContext(ctx).Take(&u, "phone=? AND status='DISABLED'", phone).Error; err != nil {
		return 0, storage.Missing(err)
	}
	return u.ID, nil
}

func (s *Service) AccountAppeal(ctx context.Context, p accountdomain.Proof, email *accountdomain.EmailProof, message string) (domain.Appeal, error) {
	if !shared.ValidLength(strings.TrimSpace(message), 10, 500) {
		return domain.Appeal{}, shared.ErrInvalid
	}
	id, err := s.appealUser(ctx, p, email)
	if err != nil {
		return domain.Appeal{}, err
	}
	return s.createAppeal(ctx, id, AppealInput{Type: "ACCOUNT", ObjectID: id, Message: message})
}

func (s *Service) AccountAppealStatus(ctx context.Context, p accountdomain.Proof, email *accountdomain.EmailProof, id shared.ID) (domain.Appeal, error) {
	var appeal domain.Appeal
	user, err := s.appealUser(ctx, p, email)
	if err != nil {
		return appeal, err
	}
	err = s.DB.WithContext(ctx).Take(&appeal, "id=? AND user_id=? AND type='ACCOUNT'", id, user).Error
	return appeal, storage.Missing(err)
}

func (s *Service) Appeal(ctx context.Context, user shared.ID, in AppealInput) (domain.Appeal, error) {
	db := s.DB.WithContext(ctx)
	switch in.Type {
	case "RECRUITMENT":
		var r recruitmentdomain.Recruitment
		if err := db.Take(&r, "id=? AND owner_id=? AND moderation_status='HIDDEN'", in.ObjectID, user).Error; err != nil {
			return domain.Appeal{}, storage.Missing(err)
		}
	case "VERIFICATION":
		i, err := s.Campus.Identity(db, user)
		if err != nil {
			return domain.Appeal{}, err
		}
		if i.VerificationID != in.ObjectID || i.RevokedAt == nil {
			return domain.Appeal{}, shared.ErrMissing
		}
	case "PHONE_CHANGE":
		in.ObjectID = user
	default:
		return domain.Appeal{}, shared.ErrInvalid
	}
	return s.createAppeal(ctx, user, in)
}

func (s *Service) createAppeal(ctx context.Context, user shared.ID, in AppealInput) (domain.Appeal, error) {
	if !shared.ValidLength(strings.TrimSpace(in.Message), 10, 500) {
		return domain.Appeal{}, shared.ErrInvalid
	}
	if err := s.Limiter.Limit(ctx, "appeal:"+shared.Number(user), 24*time.Hour, 5); err != nil {
		return domain.Appeal{}, err
	}
	r := domain.Appeal{ID: s.ID(), UserID: user, Type: in.Type, ObjectID: in.ObjectID, Message: in.Message, Status: "OPEN"}
	err := s.DB.WithContext(ctx).Create(&r).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return domain.Appeal{}, shared.Problem(409, "appeal_pending")
	}
	return r, err
}

func (s *Service) Appeals(ctx context.Context, user shared.ID, status string, limit, offset int) ([]domain.Appeal, error) {
	q := s.DB.WithContext(ctx).Model(&domain.Appeal{})
	if user != 0 {
		q = q.Where("user_id=?", user)
	}
	if status != "" {
		q = q.Where("status=?", status)
	}
	items := make([]domain.Appeal, 0)
	err := q.Order("id DESC").Limit(limit).Offset(offset).Find(&items).Error
	return items, err
}

func (s *Service) ResolveAppeal(ctx context.Context, admin, id shared.ID, resolution string) error {
	if !shared.ValidLength(strings.TrimSpace(resolution), 10, 500) {
		return shared.ErrInvalid
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var a domain.Appeal
		if err := storage.Lock(tx, &a, id); err != nil {
			return err
		}
		if a.Status != "OPEN" {
			return shared.ErrState
		}
		if err := tx.Model(&a).Updates(map[string]any{"status": "RESOLVED", "resolution": resolution, "decided_at": shared.Now()}).Error; err != nil {
			return err
		}
		if err := s.Audit(tx, admin, "appeal_resolved", id, ""); err != nil {
			return err
		}
		return s.Notification.Notify(tx, a.UserID, "APPEAL_RESOLVED", id, 0)
	})
}
