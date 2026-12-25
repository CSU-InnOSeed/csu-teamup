package application

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"strings"
	"time"

	"csu-teamup/internal/modules/notification/domain"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func qqMorning(now time.Time) time.Time {
	local := now.In(shared.Shanghai())
	if local.Hour() >= 6 {
		return now
	}
	return time.Date(local.Year(), local.Month(), local.Day(), 6, 0, 0, 0, local.Location()).UTC()
}

func (s *Service) qqApp() string {
	if s.QQ == nil {
		return ""
	}
	return s.Cipher.Digest("qq-app:" + s.QQ.AppID())
}

func (s *Service) describeQQ(setting *domain.ReviewMailSetting, now time.Time) {
	setting.QQConfigured = s.QQ != nil
	if setting.QQEnabled {
		if !setting.QQConfigured || setting.QQApp != s.qqApp() {
			setting.QQState = "unavailable"
		}
	} else if setting.QQExpiresAt != nil && !now.Before(*setting.QQExpiresAt) {
		setting.QQState = "expired"
	}
}

// This handshake doesn't change the mail route. Group IDs come only from
// authenticated @bot events, never from browser input or an ordinary QQ number.
func (s *Service) StartReviewQQ(tx *gorm.DB, version int, now time.Time) (domain.QQBinding, error) {
	var result domain.QQBinding
	if s.QQ == nil {
		return result, shared.Problem(422, "qq_not_configured")
	}
	if qqMorning(now).After(now) {
		return result, domain.ErrQQQuiet
	}
	local := now.In(shared.Shanghai())
	midnight := time.Date(local.Year(), local.Month(), local.Day()+1, 0, 0, 0, 0, local.Location()).UTC()
	result = domain.QQBinding{Version: version + 1, Command: "绑定 " + rand.Text()[:10], ExpiresAt: shared.Earlier(now.Add(2*time.Minute), midnight)}
	res := tx.Model(&domain.ReviewMailSetting{}).Where("id=1 AND version=? AND NOT qq_enabled", version).
		Updates(map[string]any{"version": result.Version, "qq_state": "connecting", "qq_app": s.qqApp(),
			"qq_expires_at": result.ExpiresAt, "qq_group": nil, "qq_proof": nil})
	if res.Error != nil {
		return result, res.Error
	}
	if res.RowsAffected != 1 {
		return result, shared.ErrVersion
	}
	return result, nil
}

// The binding survives page reloads. Every asynchronous step checks its version
// so that resetting the channel also invalidates an older pending challenge.
func (s *Service) ListenReviewQQ(binding domain.QQBinding) {
	ctx, cancel := context.WithDeadline(context.Background(), binding.ExpiresAt)
	defer cancel()
	update := func(from string, values map[string]any) error {
		res := s.DB.WithContext(ctx).Model(&domain.ReviewMailSetting{}).
			Where("id=1 AND version=? AND qq_state=? AND NOT qq_enabled AND qq_expires_at>?", binding.Version, from, shared.Now()).Updates(values)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return shared.ErrVersion
		}
		return nil
	}
	state := "connecting"
	group, err := s.QQ.WaitGroup(ctx, binding.Command, func() error {
		if err := update(state, map[string]any{"qq_state": "waiting"}); err != nil {
			return err
		}
		state = "waiting"
		return nil
	})
	if ctx.Err() != nil {
		return
	}
	if err != nil || group == "" || state != "waiting" {
		status := "connection_failed"
		for _, failure := range []*shared.Error{domain.ErrQQAccess, domain.ErrQQGateway, domain.ErrQQGatewayAddress, domain.ErrQQDial, domain.ErrQQIntent} {
			if errors.Is(err, failure) {
				status = failure.Code
				break
			}
		}
		_ = update(state, map[string]any{"qq_state": status, "qq_expires_at": nil})
		return
	}
	if update(state, map[string]any{"qq_state": "testing"}) != nil {
		return
	}
	code := strings.ToUpper(rand.Text()[:6])
	sealed, err := s.Cipher.Seal([]byte(group))
	if err == nil {
		err = s.QQ.Send(ctx, group, "【麓伴 · 校园认证】群通知测试，确认码 "+code+"。请在 5 分钟内回到管理后台输入确认码。")
	}
	if err != nil {
		status := "test_failed"
		if errors.Is(err, domain.ErrQQPermission) {
			status = "permission_denied"
			var rejection domain.QQPermissionError
			if errors.As(err, &rejection) {
				status = fmt.Sprintf("qq_denied_%d", int(rejection))
			}
		}
		if errors.Is(err, domain.ErrQQQuiet) {
			status = "quiet"
		}
		_ = update("testing", map[string]any{"qq_state": status, "qq_expires_at": nil})
		return
	}
	_ = update("testing", map[string]any{"qq_state": "confirm", "qq_expires_at": shared.Now().Add(5 * time.Minute),
		"qq_group": sealed, "qq_proof": s.qqProof(binding.Version, code)})
}

func (s *Service) qqProof(version int, code string) string {
	return s.Cipher.Digest(fmt.Sprintf("qq-confirm:%d:%s", version, strings.ToUpper(strings.TrimSpace(code))))
}

func (s *Service) ActivateReviewQQ(tx *gorm.DB, version int, code string, now time.Time) (domain.ReviewMailSetting, error) {
	var setting domain.ReviewMailSetting
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&setting, "id=1").Error; err != nil {
		return setting, err
	}
	if setting.Version != version {
		return setting, shared.ErrVersion
	}
	if s.QQ == nil || setting.QQApp != s.qqApp() || setting.QQState != "confirm" || len(setting.QQGroup) == 0 ||
		setting.QQExpiresAt == nil || !now.Before(*setting.QQExpiresAt) {
		return setting, shared.Problem(422, "qq_binding_expired")
	}
	if subtle.ConstantTimeCompare([]byte(setting.QQProof), []byte(s.qqProof(version, code))) != 1 {
		return setting, shared.Problem(422, "qq_invalid_code")
	}
	if err := tx.Model(&setting).Updates(map[string]any{"enabled": false, "qq_enabled": true, "qq_state": "active",
		"mail_epoch": gorm.Expr("mail_epoch+1"),
		"version":    version + 1, "qq_proof": nil, "qq_expires_at": nil, "qq_next_at": nil, "qq_delivery": nil}).Error; err != nil {
		return setting, err
	}
	// Carry over still pending applications once, even if five emails were waiting.
	var pending []shared.ID
	if err := tx.Table("mail_tasks m").Joins("JOIN verifications v ON v.id=m.reference").
		Where("m.kind=? AND m.status IN ('QUEUED','RETRY') AND v.status='PENDING'", verificationReview).
		Distinct("m.reference").Pluck("m.reference", &pending).Error; err != nil {
		return setting, err
	}
	for _, id := range pending {
		if err := s.queueQQ(tx, id, now); err != nil {
			return setting, err
		}
	}
	if err := stopReviewEmails(tx); err != nil {
		return setting, err
	}
	return s.ReviewMail(tx)
}
