package application

import (
	"context"
	"errors"
	"fmt"
	"net/textproto"
	"strings"
	"time"

	"csu-teamup/internal/modules/notification/domain"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const verificationReview = "VERIFICATION_REVIEW"

func (s *Service) mailSite(kind string) string {
	if (kind == verificationReview || kind == qqFallback) && s.AdminWebsite != "" {
		return strings.TrimRight(s.AdminWebsite, "/")
	}
	return strings.TrimRight(s.Website, "/")
}

func (s *Service) ReviewMail(tx *gorm.DB) (domain.ReviewMailSetting, error) {
	var setting domain.ReviewMailSetting
	err := tx.Take(&setting, "id=1").Error
	unique := make(map[string]bool)
	for _, address := range s.VerificationReviewers {
		unique[strings.ToLower(address)] = true
	}
	setting.RecipientCount = len(unique)
	s.describeQQ(&setting, shared.Now())
	return setting, err
}

func stopReviewEmails(tx *gorm.DB) error {
	return tx.Model(&domain.MailTask{}).Where("kind=? AND status IN ('QUEUED','RETRY')", verificationReview).
		Updates(map[string]any{"status": "SKIPPED", "reason": "review_mail_disabled"}).Error
}

func (s *Service) SetReviewMail(tx *gorm.DB, enabled bool, version int) (domain.ReviewMailSetting, error) {
	var empty domain.ReviewMailSetting
	res := tx.Model(&empty).Where("id=1 AND version=?", version).
		Updates(map[string]any{"enabled": enabled, "version": version + 1, "qq_enabled": false, "qq_state": "",
			"mail_epoch": gorm.Expr("CASE WHEN enabled<>? OR qq_enabled THEN mail_epoch+1 ELSE mail_epoch END", enabled),
			"qq_app":     nil, "qq_group": nil, "qq_proof": nil, "qq_expires_at": nil, "qq_next_at": nil, "qq_delivery": nil})
	if res.Error != nil {
		return empty, res.Error
	}
	if res.RowsAffected == 0 {
		return empty, shared.ErrVersion
	}
	if err := tx.Model(&domain.MailTask{}).Where("(kind=? AND status IN ('QQ_WAIT','QQ_SEND')) OR (kind=? AND status IN ('QUEUED','RETRY'))", qqReview, qqFallback).
		Updates(map[string]any{"status": "SKIPPED", "reason": "qq_disabled"}).Error; err != nil {
		return empty, err
	}
	if !enabled {
		if err := stopReviewEmails(tx); err != nil {
			return empty, err
		}
	}
	return s.ReviewMail(tx)
}

// 审核提醒不属于申请人的个人邮件。每份申请和收件邮箱只入队一次。
func (s *Service) EnqueueVerificationReview(tx *gorm.DB, id shared.ID) error {
	// 与关闭操作串行，防止暂停后仍有新任务写入。
	var setting domain.ReviewMailSetting
	if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Take(&setting, "id=1").Error; err != nil {
		return err
	}
	now := shared.Now()
	if setting.QQEnabled {
		return s.queueQQ(tx, id, now)
	}
	if !setting.Enabled || len(s.VerificationReviewers) == 0 {
		return nil
	}
	jobs := make([]domain.MailTask, 0, len(s.VerificationReviewers))
	for _, to := range s.VerificationReviewers {
		digest := s.Cipher.Digest(strings.ToLower(to))
		jobs = append(jobs, domain.MailTask{
			ID: s.ID(), Kind: verificationReview, Reference: id, Recipient: digest,
			EventKey: fmt.Sprintf("%s:%d:%s", verificationReview, id, digest),
			Status:   "QUEUED", DueAt: now, CreatedAt: now,
		})
	}
	return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "event_key"}}, DoNothing: true}).Create(&jobs).Error
}

func (s *Service) Preferences(tx *gorm.DB, id shared.ID) (domain.Preferences, error) {
	var p domain.Preferences
	res := tx.Where("user_id=?", id).Limit(1).Find(&p)
	if res.Error != nil {
		return p, res.Error
	}
	if res.RowsAffected == 0 {
		p = domain.Defaults()
		p.UserID = id
	}
	return p, nil
}

func (s *Service) SetPreferences(ctx context.Context, user shared.ID, p domain.Preferences) error {
	if err := p.Validate(); err != nil {
		return err
	}
	p.UserID = user
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&p).Error; err != nil {
			return err
		}
		var kinds []string
		if err := tx.Model(&domain.MailTask{}).Where("user_id=? AND status IN ('QUEUED','RETRY')", user).Distinct("kind").Pluck("kind", &kinds).Error; err != nil {
			return err
		}
		for _, kind := range kinds {
			if p.Enabled(kind) {
				continue
			}
			if err := tx.Model(&domain.MailTask{}).Where("user_id=? AND kind=? AND status IN ('QUEUED','RETRY')", user, kind).Updates(map[string]any{"status": "SKIPPED", "reason": "unsubscribed"}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func address(tx *gorm.DB, user shared.ID) (string, error) {
	var u struct{ Email *string }
	err := tx.Table("users").Select("email").Where("id=? AND status='ACTIVE'", user).Limit(1).Find(&u).Error
	if err != nil || u.Email == nil {
		return "", err
	}
	return *u.Email, nil
}

// Enqueue runs in the caller's business transaction. Store IDs, never the message
// body or the actual address. Each notification may produce at most one mail.
func (s *Service) Enqueue(tx *gorm.DB, n domain.Notification) error {
	if _, ok := templates[n.Type]; !ok {
		return nil
	}
	p, err := s.Preferences(tx, n.UserID)
	if err != nil || !p.Enabled(n.Type) {
		return err
	}
	to, err := address(tx, n.UserID)
	if err != nil || to == "" {
		return err
	}
	now := shared.Now()
	job := domain.MailTask{ID: s.ID(), UserID: n.UserID, Kind: n.Type, Reference: n.Reference, RecruitmentID: n.RecruitmentID,
		Recipient: s.Cipher.Digest(to), EventKey: fmt.Sprintf("%d:%s:%d", n.UserID, n.Type, n.ID), Status: "QUEUED", DueAt: now, CreatedAt: now}
	switch n.Type {
	case "APPLICATION_PENDING", "APPLICATION_NUDGE":
		job.GroupKey = fmt.Sprintf("pending:%d:%d:%s", n.UserID, n.RecruitmentID, job.Recipient)
		job.DueAt = now.Add(15 * time.Minute)
	case "CHAT_UNREAD":
		job.GroupKey = fmt.Sprintf("chat:%d:%d:%s", n.UserID, n.Reference, job.Recipient)
		job.DueAt = now.Add(30 * time.Minute)
	case "ACTIVITY_RESCHEDULED", "RECRUITMENT_CANCEL":
		if err = tx.Model(&domain.MailTask{}).Where("user_id=? AND recruitment_id=? AND kind='ACTIVITY_RESCHEDULED' AND status IN ('QUEUED','RETRY')", n.UserID, n.RecruitmentID).Updates(map[string]any{"status": "SKIPPED", "reason": "superseded"}).Error; err != nil {
			return err
		}
	}
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&job).Error
}

func (s *Service) ChatMail(tx *gorm.DB, user, conversation, recruitment, message shared.ID) error {
	var muted bool
	if err := tx.Raw("SELECT muted FROM chat_participants WHERE user_id=? AND conversation_id=?", user, conversation).Scan(&muted).Error; err != nil || muted {
		return err
	}
	return s.Enqueue(tx, domain.Notification{ID: message, UserID: user, Type: "CHAT_UNREAD", Reference: conversation, RecruitmentID: recruitment})
}

var templates = map[string]string{
	"PASSWORD_RESET": "已通过绑定邮箱重设密码", "PASSWORD_CHANGED": "账号密码已修改",
	"VERIFICATION_APPROVED": "校园认证已通过", "VERIFICATION_REJECTED": "校园认证需补充材料",
	"APPLICATION_ACCEPTED": "加入申请已通过", "APPLICATION_REJECTED": "加入申请未通过",
	"APPLICATION_INVALIDATED": "加入申请已失效", "JOINED": "你已成功加入队伍",
	"INVITATION_JOINED": "你已接受邀请并加入队伍", "WAITLIST_JOINED": "候补成功，你已加入队伍",
	"APPLICATION_PENDING": "有新的加入申请", "APPLICATION_NUDGE": "有申请等待处理", "CHAT_UNREAD": "你有未读私聊",
	"ACTIVITY_RESCHEDULED": "活动时间已变更", "RECRUITMENT_CANCEL": "活动已取消",
	"OCCURRENCE_CHANGED": "活动场次已改期", "OCCURRENCE_CANCELLED": "活动场次已取消", "OCCURRENCE_MOVED": "场次地点已变更，请核对活动安排",
	"INVITATION_PENDING": "收到组队邀请", "WAITLIST_OFFER": "有候补名额等待确认",
	"FAVORITE_DEADLINE": "收藏的招募即将截止", "FAVORITE_OPEN": "收藏的队伍又有名额了",
	"FAVORITE_LOW": "收藏的队伍只剩一个名额", "SUBSCRIPTION_MATCH": "有符合你订阅条件的新招募",
	"ACTIVITY_START": "活动即将开始",
}

func mailPath(j domain.MailTask) string {
	team := "/recruitments/" + shared.Number(j.RecruitmentID)
	switch j.Kind {
	case "PASSWORD_RESET", "PASSWORD_CHANGED":
		return "/me/help"
	case "VERIFICATION_APPROVED":
		return "/me/verification?continue=1"
	case "VERIFICATION_REJECTED":
		return "/me/verification"
	case "APPLICATION_PENDING", "APPLICATION_NUDGE":
		return team + "/applications?filter=PENDING&focus=" + shared.Number(j.Reference)
	case "APPLICATION_ACCEPTED", "APPLICATION_REJECTED", "APPLICATION_INVALIDATED":
		return "/me/applications?focus=" + shared.Number(j.Reference)
	case "CHAT_UNREAD":
		return "/messages/" + shared.Number(j.Reference)
	case "INVITATION_PENDING":
		return "/me/invitations?focus=" + shared.Number(j.Reference)
	case "WAITLIST_OFFER":
		return "/me/applications?tab=waitlist&action=" + shared.Number(j.Reference)
	case "ACTIVITY_START", "OCCURRENCE_CHANGED", "OCCURRENCE_CANCELLED", "OCCURRENCE_MOVED":
		return "/me/calendar?focus=" + shared.Number(j.Reference)
	}
	return team
}

// A queued digest is anchored to the first notice. Its application might be
// withdrawn before delivery, so use another live notice in the same group as
// the link target. Older unrelated applications count towards the workload,
// but they cannot revive a withdrawn or blocked nudge.
func pendingDigest(tx *gorm.DB, j *domain.MailTask, now time.Time) (string, error) {
	var digest struct {
		Total int64
		Focus shared.ID
	}
	err := tx.Raw(`WITH pending AS (
 SELECT a.id, a.user_id FROM applications a JOIN recruitments r ON r.id=a.recruitment_id
 WHERE r.owner_id=? AND r.id=? AND a.status='PENDING' AND NOT a.reconfirm AND r.activity_status='ACTIVE'
 AND r.moderation_status='NORMAL' AND r.recruit_status<>'CLOSED' AND r.deadline>?)
 SELECT (SELECT count(*) FROM pending) AS total, n.reference AS focus
 FROM notifications n JOIN pending p ON p.id=n.reference
 WHERE n.user_id=? AND n.recruitment_id=? AND (n.created_at>=? OR (n.reference=? AND n.type=?))
 AND (n.type='APPLICATION_PENDING' OR (n.type='APPLICATION_NUDGE' AND NOT EXISTS(
   SELECT 1 FROM chat_blocks b WHERE (b.blocker_id,b.blocked_id) IN ((p.user_id,n.user_id),(n.user_id,p.user_id)))))
 ORDER BY n.created_at,n.id LIMIT 1`, j.UserID, j.RecruitmentID, now,
		j.UserID, j.RecruitmentID, j.CreatedAt, j.Reference, j.Kind).Scan(&digest).Error
	if err != nil || digest.Focus == 0 {
		return "", err
	}
	j.Reference = digest.Focus
	return fmt.Sprintf("有 %d 条加入申请待处理", digest.Total), nil
}

func (s *Service) current(tx *gorm.DB, j *domain.MailTask, now time.Time) (string, error) {
	title := templates[j.Kind]
	if title == "" {
		return "", nil
	}
	var count int64
	var err error
	switch j.Kind {
	case "APPLICATION_PENDING", "APPLICATION_NUDGE":
		return pendingDigest(tx, j, now)
	case "CHAT_UNREAD":
		start := now.In(shared.Shanghai())
		day := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, shared.Shanghai())
		err = tx.Raw(`SELECT count(*) FROM chat_participants p WHERE p.conversation_id=? AND p.user_id=? AND NOT p.muted
  AND NOT EXISTS (SELECT 1 FROM chat_participants peer JOIN chat_blocks b ON (b.blocker_id,b.blocked_id) IN ((peer.user_id,p.user_id),(p.user_id,peer.user_id)) WHERE peer.conversation_id=p.conversation_id AND peer.user_id<>p.user_id)
  AND EXISTS (SELECT 1 FROM chat_messages m WHERE m.conversation_id=p.conversation_id AND m.sender_id<>p.user_id AND m.id>p.last_read_message_id AND m.created_at<=?)
  AND NOT EXISTS (SELECT 1 FROM mail_tasks t WHERE t.user_id=p.user_id AND t.reference=p.conversation_id AND t.kind='CHAT_UNREAD' AND t.status IN ('SENT','SENDING','UNCERTAIN') AND t.updated_at>=?)`, j.Reference, j.UserID, now.Add(-30*time.Minute), day).Scan(&count).Error
		if err != nil || count == 0 {
			return "", err
		}
	case "ACTIVITY_RESCHEDULED", "RECRUITMENT_CANCEL", "JOINED", "INVITATION_JOINED", "WAITLIST_JOINED", "APPLICATION_ACCEPTED":
		state := "ACTIVE"
		if j.Kind == "RECRUITMENT_CANCEL" {
			state = "CANCELLED"
		}
		err = tx.Raw(`SELECT count(*) FROM memberships m JOIN recruitments r ON r.id=m.recruitment_id
    WHERE r.id=? AND m.user_id=? AND m.left_at IS NULL AND r.activity_status=? AND r.moderation_status='NORMAL'`, j.RecruitmentID, j.UserID, state).Scan(&count).Error
		if err != nil || count == 0 {
			return "", err
		}
	}
	if s.Eligible != nil {
		ok, err := s.Eligible(tx, *j, now)
		if err != nil || !ok {
			return "", err
		}
	}
	return title, nil
}

// Claim before contacting SMTP. Stale claims are uncertain, never blindly retried.
func (s *Service) Deliver(ctx context.Context, now time.Time) error {
	if s.Mailer == nil {
		return nil
	}
	db := s.DB.WithContext(ctx)
	if err := db.Model(&domain.MailTask{}).Where("status='SENDING' AND updated_at<?", now.Add(-10*time.Minute)).Updates(map[string]any{"status": "UNCERTAIN", "reason": "interrupted"}).Error; err != nil {
		return err
	}
	for range 100 {
		var job domain.MailTask
		var reviewSetting domain.ReviewMailSetting
		var target, subject string
		err := db.Transaction(func(tx *gorm.DB) error {
			res := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Where("status IN ('QUEUED','RETRY') AND due_at<=?", now).Order("due_at,id").Limit(1).Find(&job)
			if res.Error != nil || res.RowsAffected == 0 {
				return res.Error
			}
			skip := func(reason string) error {
				return tx.Model(&job).Updates(map[string]any{"status": "SKIPPED", "reason": reason}).Error
			}
			claim := func(to, title string) error {
				target, subject = to, title
				return tx.Model(&job).Updates(map[string]any{"status": "SENDING", "attempts": job.Attempts + 1}).Error
			}
			if job.Kind == verificationReview || job.Kind == qqFallback {
				if err := tx.Take(&reviewSetting, "id=1").Error; err != nil {
					return err
				}
				if job.Kind == qqFallback {
					if !reviewSetting.QQEnabled || len(s.VerificationReviewers) == 0 || job.Recipient != s.Cipher.Digest(strings.ToLower(s.VerificationReviewers[0])) {
						return skip("qq_fallback_disabled")
					}
					var pending int64
					if err := pendingQQ(tx, job.EventKey).Count(&pending).Error; err != nil {
						return err
					}
					if pending == 0 {
						return skip("obsolete")
					}
					return claim(s.VerificationReviewers[0], "QQ 群提醒未确认，校园认证待审核")
				}
				if !reviewSetting.Enabled {
					return skip("review_mail_disabled")
				}
				for _, to := range s.VerificationReviewers {
					if s.Cipher.Digest(strings.ToLower(to)) == job.Recipient {
						return claim(to, "收到新的校园认证申请")
					}
				}
				return skip("reviewer_removed")
			}
			p, err := s.Preferences(tx, job.UserID)
			if err != nil {
				return err
			}
			if !p.Enabled(job.Kind) {
				return skip("unsubscribed")
			}
			if next := p.Next(job.Kind, now); next.After(now) {
				return tx.Model(&job).Updates(map[string]any{"due_at": next, "quiet_delayed": true}).Error
			}
			to, err := address(tx, job.UserID)
			if err != nil {
				return err
			}
			if to == "" || s.Cipher.Digest(to) != job.Recipient {
				return skip("binding_changed")
			}
			title, err := s.current(tx, &job, now)
			if err != nil {
				return err
			}
			if title == "" {
				return skip("obsolete")
			}
			return claim(to, title)
		})
		if err != nil || job.ID == 0 {
			return err
		}
		if target == "" {
			continue
		}
		site := s.mailSite(job.Kind)
		stamp := job.CreatedAt.In(shared.Shanghai()).Format("2006-01-02 15:04")
		var body string
		if job.Kind == qqFallback {
			body = "QQ 群提醒未能确认送达，仍有校园认证申请待处理。请登录麓伴管理后台查看待审核列表，并检查群机器人权限。\n"
			if site != "" {
				body += site + "/admin/verification-requests?status=PENDING\n"
			}
		} else if job.Kind == verificationReview {
			body = fmt.Sprintf("有一份新的校园认证申请，请登录麓伴管理后台审核。\n提交时间 %s（北京时间）\n申请编号 %d\n\n如已处理，请忽略此邮件。\n", stamp, job.Reference)
			if site != "" {
				body += fmt.Sprintf("查看申请 %s/admin/verification-requests/%d\n", site, job.Reference)
			}
		} else {
			body = fmt.Sprintf("%s\n发生时间 %s（北京时间）\n\n前往麓伴查看 %s%s\n管理通知偏好 %s/me/settings\n", subject, stamp, site, mailPath(job), site)
		}
		sendErr := s.Mailer.SendNotice(ctx, target, "麓伴 · "+subject, body)
		update := deliveryResult(sendErr, job.Attempts, now)
		// SMTP 发送期间可能已暂停。旧任务不能在重新开启后重试。
		if (job.Kind == verificationReview || job.Kind == qqFallback) && update["status"] == "RETRY" {
			err = db.Transaction(func(tx *gorm.DB) error {
				var current domain.ReviewMailSetting
				if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Take(&current, "id=1").Error; err != nil {
					return err
				}
				if current.MailEpoch != reviewSetting.MailEpoch || (job.Kind == verificationReview && !current.Enabled) || (job.Kind == qqFallback && !current.QQEnabled) {
					update = map[string]any{"status": "SKIPPED", "reason": "review_mail_disabled"}
				}
				return tx.Model(&job).Where("status='SENDING'").Updates(update).Error
			})
			if err != nil {
				return err
			}
			continue
		}
		if err = db.Model(&job).Where("status='SENDING'").Updates(update).Error; err != nil {
			return err
		}
	}
	return nil
}

func deliveryResult(err error, attempts int, now time.Time) map[string]any {
	if err == nil {
		return map[string]any{"status": "SENT", "reason": ""}
	}
	var smtpErr *textproto.Error
	switch {
	case errors.As(err, &smtpErr) && smtpErr.Code >= 500:
		return map[string]any{"status": "FAILED", "reason": "rejected"}
	case errors.Is(err, shared.ErrMailUncertain) && smtpErr == nil:
		return map[string]any{"status": "UNCERTAIN", "reason": "unconfirmed"}
	case attempts >= 4:
		return map[string]any{"status": "FAILED", "reason": "retry_exhausted"}
	default:
		delays := []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute}
		return map[string]any{"status": "RETRY", "reason": "temporary", "due_at": now.Add(delays[max(0, attempts-1)])}
	}
}
