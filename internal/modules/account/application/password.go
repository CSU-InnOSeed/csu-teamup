package application

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"time"

	"csu-teamup/internal/modules/account/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ResetPasswordInput struct {
	domain.EmailProof
	Next string `json:"new_password"`
}
type StudentPasswordInput struct {
	Current string `json:"current_password"`
	Next    string `json:"new_password"`
}

// Bind a recovery proof to this account and this specific binding. A later
// reassignment of the address or a password change invalidates the proof.
func resetPurpose(u domain.User) string {
	return "reset:" + shared.Number(u.AuthVersion)
}

func (s *Service) sendReset(ctx context.Context, email string) (Challenge, error) {
	prefix := s.challengePrefix("mail", email)
	id, ttl, err := s.reserveChallenge(ctx, prefix, "email_rate_limited")
	if err != nil {
		return Challenge{}, err
	}
	var u domain.User
	err = s.DB.WithContext(ctx).Take(&u, "email=? AND status='ACTIVE' AND password_hash IS NOT NULL", email).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return Challenge{}, err
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return Challenge{}, err
	}
	code := fmt.Sprintf("%06d", n)
	if u.ID != 0 && len(u.PasswordHash) > 0 {
		if err = s.Mail.Send(ctx, email, code, "reset", id); err != nil {
			return Challenge{}, shared.Problem(503, "email_send_failed")
		}
		// An observation must never prevent the student from using a delivered code.
		_ = storage.Observe(s.DB.WithContext(ctx), u.ID, "reset_delivered", 0, "")
	}
	purpose := resetPurpose(u)
	digest := s.Cipher.Digest("mail:" + email + ":" + purpose + ":" + shared.Number(u.ID) + ":" + id + ":" + code)
	if err = s.saveChallenge(ctx, prefix, purpose, u.ID, id, digest, ttl); err != nil {
		return Challenge{}, err
	}
	return Challenge{ID: id, ExpiresIn: 300, ResendAfter: 60}, nil
}

func (s *Service) ResetPassword(ctx context.Context, in ResetPasswordInput) error {
	email, err := domain.NormalizeEmail(in.Email)
	if err != nil {
		return err
	}
	if len(in.Next) < 8 || len(in.Next) > 72 {
		return shared.Problem(422, "invalid_password")
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var u domain.User
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&u, "email=? AND status='ACTIVE'", email).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err != nil || len(u.PasswordHash) == 0 {
			return shared.Problem(422, "invalid_email_code")
		}
		if _, err := s.ConsumeEmail(ctx, u.ID, in.EmailProof, resetPurpose(u)); err != nil {
			return err
		}
		return s.replaceStudentPassword(tx, u, in.Next, "PASSWORD_RESET")
	})
}

func (s *Service) ChangeStudentPassword(ctx context.Context, p domain.Principal, in StudentPasswordInput) error {
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var u domain.User
		if err := storage.Lock(tx, &u, p.ID); err != nil {
			return err
		}
		if u.Status != "ACTIVE" || u.AuthVersion != p.Version {
			return shared.ErrAuth
		}
		if len(in.Current) > 72 || bcrypt.CompareHashAndPassword(u.PasswordHash, []byte(in.Current)) != nil {
			return shared.Problem(422, "current_password_invalid")
		}
		return s.replaceStudentPassword(tx, u, in.Next, "PASSWORD_CHANGED")
	})
}

func (s *Service) replaceStudentPassword(tx *gorm.DB, u domain.User, next, kind string) error {
	hash, err := StudentPasswordHash(next)
	if err != nil {
		return err
	}
	if err = tx.Model(&u).Updates(map[string]any{"password_hash": hash, "auth_version": u.AuthVersion + 1}).Error; err != nil {
		return err
	}
	return s.Notification.Notify(tx, u.ID, kind, u.ID, 0)
}

// Rotate the current session in the same transaction as the account version.
// A failure to issue the replacement leaves all old sessions valid.
func (s *Service) LogoutOthers(ctx context.Context, p domain.Principal) (Tokens, error) {
	var result Tokens
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var u domain.User
		if err := storage.Lock(tx, &u, p.ID); err != nil {
			return err
		}
		if u.Status != "ACTIVE" || u.AuthVersion != p.Version {
			return shared.ErrAuth
		}
		p.Version++
		if err := tx.Model(&u).Update("auth_version", p.Version).Error; err != nil {
			return err
		}
		p.Family = rand.Text()
		var err error
		result, err = s.newTokens(ctx, p, shared.Now().Add(30*24*time.Hour), "")
		return err
	})
	return result, err
}
