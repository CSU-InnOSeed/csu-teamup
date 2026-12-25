package application

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"csu-teamup/internal/modules/notification/domain"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	qqReview   = "VERIFICATION_QQ"
	qqFallback = "VERIFICATION_QQ_FALLBACK"
)

// Share the durable outbox and event key with the mail worker, but use separate
// ready and claimed states. SMTP must never claim an individual group reminder.
func (s *Service) queueQQ(tx *gorm.DB, id shared.ID, now time.Time) error {
	job := domain.MailTask{ID: s.ID(), Kind: qqReview, Reference: id, EventKey: qqReview + ":" + shared.Number(id),
		Status: "QQ_WAIT", DueAt: qqMorning(now), CreatedAt: now}
	return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "event_key"}}, DoNothing: true}).Create(&job).Error
}

func pendingQQ(tx *gorm.DB, batch string) *gorm.DB {
	return tx.Table("mail_tasks m").Joins("JOIN verifications v ON v.id=m.reference").
		Where("m.kind=? AND m.group_key=? AND v.status='PENDING'", qqReview, batch)
}

type qqBatch struct {
	key            string
	attempt        int
	version        int
	group, message string
}

// Setting lock serializes claims and channel changes across API instances.
// Never hold it while talking to QQ. Requests arriving in flight stay queued.
func (s *Service) DeliverQQ(ctx context.Context, now time.Time) error {
	if qqMorning(now).After(now) {
		return nil
	}
	db := s.DB.WithContext(ctx)
	var batch qqBatch
	err := db.Transaction(func(tx *gorm.DB) error {
		var setting domain.ReviewMailSetting
		res := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where("id=1 AND qq_enabled AND (qq_next_at IS NULL OR qq_next_at<=?)", now).
			Where("EXISTS (SELECT 1 FROM mail_tasks WHERE kind=? AND status IN ('QQ_WAIT','QQ_SEND') AND due_at<=?)", qqReview, now).
			Limit(1).Find(&setting)
		if res.Error != nil || res.RowsAffected == 0 {
			return res.Error
		}
		var active domain.MailTask
		res = tx.Where("kind=? AND status='QQ_SEND'", qqReview).Limit(1).Find(&active)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected > 0 {
			if active.UpdatedAt.After(now.Add(-2 * time.Minute)) {
				return nil
			}
			// Process interrupted after claiming. Delivery may have succeeded.
			return s.finishQQ(tx, qqBatch{key: active.GroupKey, version: setting.Version}, now, domain.ErrQQUncertain)
		}
		key := qqFallback + ":" + shared.Number(s.ID())
		res = tx.Model(&domain.MailTask{}).Where("kind=? AND status='QQ_WAIT' AND due_at<=?", qqReview, now).
			Updates(map[string]any{"group_key": key, "status": "QQ_SEND", "attempts": gorm.Expr("attempts+1"), "updated_at": now})
		if res.Error != nil || res.RowsAffected == 0 {
			return res.Error
		}
		var counts struct{ Fresh, Total, Attempt int }
		if err := pendingQQ(tx, key).Select(`count(*) AS fresh, coalesce(max(m.attempts),0) AS attempt,
			(SELECT count(*) FROM verifications WHERE status='PENDING') AS total`).Scan(&counts).Error; err != nil {
			return err
		}
		if counts.Fresh == 0 {
			return tx.Model(&domain.MailTask{}).Where("kind=? AND group_key=?", qqReview, key).
				Updates(map[string]any{"status": "SKIPPED", "reason": "obsolete"}).Error
		}
		claim := qqBatch{key: key, attempt: counts.Attempt, version: setting.Version}
		if s.QQ == nil || setting.QQApp != s.qqApp() {
			return s.finishQQ(tx, claim, now, domain.ErrQQPermission)
		}
		group, err := s.Cipher.Open(setting.QQGroup)
		if err != nil || len(group) == 0 {
			return s.finishQQ(tx, claim, now, domain.ErrQQPermission)
		}
		claim.group = string(group)
		claim.message = fmt.Sprintf("【麓伴 · 校园认证】\n本次新增待审 %d 份，当前共 %d 份待审核。\n请前往管理后台处理。%s",
			counts.Fresh, counts.Total, now.In(shared.Shanghai()).Format("01-02 15:04"))
		batch = claim
		return nil
	})
	if err != nil || batch.key == "" {
		return err
	}
	sendCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	sendErr := s.QQ.Send(sendCtx, batch.group, batch.message)
	return db.Transaction(func(tx *gorm.DB) error {
		var setting domain.ReviewMailSetting
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&setting, "id=1").Error; err != nil {
			return err
		}
		if !setting.QQEnabled || setting.Version != batch.version {
			return nil
		}
		return s.finishQQ(tx, batch, now, sendErr)
	})
}

func (s *Service) finishQQ(tx *gorm.DB, batch qqBatch, now time.Time, sendErr error) error {
	next := qqMorning(now.Add(5 * time.Minute))
	status, reason, display := "SENT", "", "sent"
	switch {
	case sendErr == nil:
	case errors.Is(sendErr, domain.ErrQQQuiet):
		next = qqMorning(now.Add(time.Minute))
		status, reason, display = "QQ_WAIT", "quiet", "retry"
	case batch.attempt < 3 && !errors.Is(sendErr, domain.ErrQQPermission) && !errors.Is(sendErr, domain.ErrQQUncertain):
		next = qqMorning(now.Add(time.Duration(batch.attempt) * time.Minute))
		status, reason, display = "QQ_WAIT", "temporary", "retry"
	default:
		status, reason, display = "FAILED", "qq_failed", "failed"
		if len(s.VerificationReviewers) > 0 && s.Mailer != nil {
			job := domain.MailTask{ID: s.ID(), Kind: qqFallback, Recipient: s.Cipher.Digest(strings.ToLower(s.VerificationReviewers[0])),
				EventKey: batch.key, Status: "QUEUED", DueAt: now, CreatedAt: now}
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&job).Error; err != nil {
				return err
			}
			display = "fallback"
		}
	}
	if err := tx.Model(&domain.MailTask{}).Where("kind=? AND status='QQ_SEND' AND group_key=?", qqReview, batch.key).
		Updates(map[string]any{"status": status, "reason": reason, "due_at": next}).Error; err != nil {
		return err
	}
	return tx.Model(&domain.ReviewMailSetting{}).Where("id=1 AND version=?", batch.version).
		Updates(map[string]any{"qq_next_at": next, "qq_delivery": display}).Error
}
