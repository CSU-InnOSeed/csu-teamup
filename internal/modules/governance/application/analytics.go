package application

import (
	"context"
	"strings"
	"time"

	accountdomain "csu-teamup/internal/modules/account/domain"
	assetdomain "csu-teamup/internal/modules/asset/domain"
	campusdomain "csu-teamup/internal/modules/campus/domain"
	"csu-teamup/internal/modules/governance/domain"
	notificationdomain "csu-teamup/internal/modules/notification/domain"
	recruitmentdomain "csu-teamup/internal/modules/recruitment/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type EventInput struct {
	Elapsed   *int      `json:"elapsed_seconds,omitempty"`
	ID        string    `json:"id"`
	Type      string    `json:"type"`
	Reference shared.ID `json:"reference_id,string"`
	Channel   string    `json:"channel,omitempty"`
}

func (s *Service) Events(ctx context.Context, user shared.ID, events []EventInput) error {
	if len(events) < 1 || len(events) > 20 {
		return shared.ErrInvalid
	}
	rows := make([]domain.Event, 0, len(events))
	for _, e := range events {
		if len(e.ID) != 36 || strings.IndexFunc(e.ID, func(r rune) bool { return !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r == '-') }) >= 0 {
			return shared.ErrInvalid
		}
		if e.Elapsed != nil && e.Type != "editor_published" && e.Type != "editor_cancelled" {
			return shared.ErrInvalid
		}
		switch e.Type {
		case "subscription_view", "subscription_saved":
			if !shared.OneOf(e.Channel, "EMPTY", "RESULTS") {
				return shared.ErrInvalid
			}
		case "editor_published", "editor_cancelled":
			if !shared.OneOf(e.Channel, "HISTORY", "TEMPLATE", "BLANK", "DRAFT", "EXAMPLE") || e.Elapsed == nil || *e.Elapsed < 0 || *e.Elapsed > 604800 {
				return shared.ErrInvalid
			}
		case "discovery_view", "recruitment_view", "notification_opened":
			if e.Channel != "" {
				return shared.ErrInvalid
			}
		case "contact_opened", "contact_copied":
			if e.Type == "contact_opened" && e.Channel == "" {
				break
			}
			if !shared.OneOf(e.Channel, "WECHAT", "QQ", "QQ_GROUP", "WECHAT_QR", "QQ_QR") {
				return shared.ErrInvalid
			}
		default:
			return shared.ErrInvalid
		}
		rows = append(rows, domain.Event{ID: e.ID, UserID: user, Type: e.Type, Reference: e.Reference, Channel: e.Channel, Elapsed: e.Elapsed})
	}
	db := s.DB.WithContext(ctx)
	for _, e := range rows {
		switch e.Type {
		case "subscription_view", "editor_cancelled":
			if user == 0 || e.Reference != 0 {
				return shared.ErrInvalid
			}
		case "editor_published":
			var ok bool
			if err := db.Raw("SELECT EXISTS(SELECT 1 FROM recruitments WHERE id=? AND publisher_id=? AND created_at>now()-interval '10 minutes')", e.Reference, user).Scan(&ok).Error; err != nil {
				return err
			}
			if user == 0 || !ok {
				return shared.ErrInvalid
			}
		case "subscription_saved":
			var ok bool
			if err := db.Raw("SELECT EXISTS(SELECT 1 FROM subscriptions WHERE id=? AND user_id=?)", e.Reference, user).Scan(&ok).Error; err != nil {
				return err
			}
			if user == 0 || !ok {
				return shared.ErrInvalid
			}
		case "discovery_view":
			if e.Reference != 0 {
				return shared.ErrInvalid
			}
		case "recruitment_view":
			if _, _, err := s.Recruitment.Readable(db, user, e.Reference); err != nil {
				return err
			}
		case "notification_opened":
			var n notificationdomain.Notification
			if err := db.Take(&n, "id=? AND user_id=?", e.Reference, user).Error; err != nil {
				return storage.Missing(err)
			}
		default:
			if _, err := s.Recruitment.ContactAccess(db, user, e.Reference); err != nil {
				return err
			}
		}
	}
	return db.Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error
}

type Metric struct {
	Category       string `json:"category"`
	Published      int64  `json:"published"`
	Eligible       int64  `json:"eligible_7d"`
	Grouped        int64  `json:"grouped_7d"`
	Cancelled      int64  `json:"cancelled"`
	NoResponse     int64  `json:"no_response"`
	VoluntaryExits int64  `json:"voluntary_exits"`
}

func (s *Service) Stats(ctx context.Context) (map[string]any, error) {
	t := shared.Now()
	db := s.DB.WithContext(ctx)
	age := t.AddDate(0, 0, -7)
	groups := make([]Metric, 0)
	err := db.Raw(`SELECT r.category, count(*) published, count(*) FILTER (WHERE r.created_at <= ?) eligible,
	  count(*) FILTER (WHERE r.created_at <= ? AND EXISTS (SELECT 1 FROM applications a WHERE a.recruitment_id=r.id AND a.status='ACCEPTED' AND a.decided_at < r.created_at + INTERVAL '7 days')) grouped,
	  count(*) FILTER (WHERE r.activity_status='CANCELLED') cancelled,
      count(*) FILTER (WHERE NOT EXISTS (SELECT 1 FROM applications a WHERE a.recruitment_id=r.id)) no_response,
      sum((SELECT count(*) FROM memberships m WHERE m.recruitment_id=r.id AND m.left_at IS NOT NULL AND NOT m.removed)) voluntary_exits
      FROM recruitments r GROUP BY r.category ORDER BY r.category`, age, age).Scan(&groups).Error
	if err != nil {
		return nil, err
	}
	type Distribution struct {
		Sample int64    `json:"sample"`
		Median *float64 `json:"median_seconds"`
		P90    *float64 `json:"p90_seconds"`
	}
	query := func(sql string, args ...any) (Distribution, error) {
		var r Distribution
		err := db.Raw(sql, args...).Scan(&r).Error
		return r, err
	}
	wait, err := query(`SELECT count(*) sample, percentile_cont(0.5) WITHIN GROUP (ORDER BY seconds) median, percentile_cont(0.9) WITHIN GROUP (ORDER BY seconds) p90
	  FROM (SELECT EXTRACT(EPOCH FROM decided_at-created_at) seconds FROM applications WHERE method='APPLICATION' AND status IN ('ACCEPTED','REJECTED')) x`)
	if err != nil {
		return nil, err
	}
	first := map[string]Distribution{}
	for _, method := range []string{"APPLICATION", "DIRECT"} {
		first[method], err = query(`SELECT count(*) sample, percentile_cont(0.5) WITHIN GROUP (ORDER BY seconds) median, percentile_cont(0.9) WITHIN GROUP (ORDER BY seconds) p90
		  FROM (SELECT EXTRACT(EPOCH FROM min(a.created_at)-r.created_at) seconds FROM recruitments r JOIN applications a ON a.recruitment_id=r.id
		  WHERE a.method=? GROUP BY r.id) x`, method)
		if err != nil {
			return nil, err
		}
	}
	var applications struct{ Eligible, Accepted int64 }
	if err := db.Raw(`SELECT count(*) eligible,count(*) FILTER (WHERE status='ACCEPTED' AND decided_at<created_at+INTERVAL '7 days') accepted FROM applications
	  WHERE method='APPLICATION' AND created_at<=?`, age).Scan(&applications).Error; err != nil {
		return nil, err
	}
	var reuse struct{ Eligible, Reused int64 }
	if err := db.Raw(`WITH first AS (SELECT publisher_id,min(recruitments.created_at) first_at FROM recruitments GROUP BY publisher_id)
	  SELECT count(*) eligible,count(*) FILTER (WHERE EXISTS (SELECT 1 FROM recruitments r WHERE r.publisher_id=first.publisher_id AND r.created_at>first_at AND r.created_at<first_at+INTERVAL '30 days')) reused FROM first WHERE first_at<=?`, t.AddDate(0, 0, -30)).Scan(&reuse).Error; err != nil {
		return nil, err
	}
	var contact struct{ Eligible, Used int64 }
	if err := db.Raw(`SELECT count(*) eligible,count(*) FILTER (WHERE EXISTS (
        SELECT 1 FROM events e WHERE e.type IN ('contact_opened','contact_copied')
        AND e.reference=a.recruitment_id AND e.user_id=a.user_id AND e.created_at>=a.decided_at AND e.created_at<a.decided_at+INTERVAL '7 days'
      )) used FROM applications a WHERE a.status='ACCEPTED' AND a.decided_at BETWEEN ? AND ?`, t.AddDate(0, 0, -90), age).Scan(&contact).Error; err != nil {
		return nil, err
	}
	verification, err := query(`SELECT count(*) sample, percentile_cont(0.5) WITHIN GROUP (ORDER BY seconds) median, percentile_cont(0.9) WITHIN GROUP (ORDER BY seconds) p90
      FROM (SELECT EXTRACT(EPOCH FROM decided_at-created_at) seconds FROM verifications WHERE reviewer_id IS NOT NULL AND status IN ('APPROVED','REJECTED')) x`)
	if err != nil {
		return nil, err
	}
	var reviews struct{ Reviewed, Rejected int64 }
	if err := db.Raw(`SELECT count(*) reviewed,count(*) FILTER (WHERE status='REJECTED') rejected
      FROM verifications WHERE reviewer_id IS NOT NULL AND status IN ('APPROVED','REJECTED')`).Scan(&reviews).Error; err != nil {
		return nil, err
	}
	var pending struct {
		Count         int64    `json:"count"`
		OldestSeconds *float64 `json:"oldest_seconds"`
	}
	if err := db.Raw(`SELECT count(*) count, max(EXTRACT(EPOCH FROM NOW()-a.created_at)) oldest_seconds
      FROM applications a JOIN recruitments r ON r.id=a.recruitment_id WHERE a.status='PENDING' AND NOT a.reconfirm
      AND r.deadline>NOW() AND r.activity_status='ACTIVE' AND r.recruit_status<>'CLOSED' AND r.moderation_status='NORMAL'`).Scan(&pending).Error; err != nil {
		return nil, err
	}
	return map[string]any{"category": groups, "first_response": first, "application_wait": wait, "pending_applications": pending, "verification_wait": verification,
		"verification_decisions":    map[string]int64{"reviewed": reviews.Reviewed, "rejected": reviews.Rejected},
		"contact_usage_7d":          map[string]int64{"eligible": contact.Eligible, "used": contact.Used},
		"application_acceptance_7d": map[string]int64{"eligible": applications.Eligible, "accepted": applications.Accepted},
		"organizer_reuse_30d":       map[string]int64{"eligible": reuse.Eligible, "reused": reuse.Reused}}, nil
}

func (s *Service) Overview(ctx context.Context) (map[string]int64, error) {
	db := s.DB.WithContext(ctx)
	t := shared.Now()
	result := map[string]int64{}
	for _, q := range []struct {
		name string
		db   *gorm.DB
	}{
		{"pending_verifications", db.Model(&campusdomain.Verification{}).Where("status='PENDING'")},
		{"overdue_verifications", db.Model(&campusdomain.Verification{}).Where("status='PENDING' AND created_at<=?", t.Add(-24*time.Hour))},
		{"open_reports", db.Model(&domain.Report{}).Where("status IN ('OPEN','IN_REVIEW')")},
		{"open_feedback", db.Model(&domain.Feedback{}).Where("status='OPEN'")},
		{"deletion_requests", db.Model(&accountdomain.User{}).Where("status='DELETION_PENDING'")},
		{"active_recruitments", db.Model(&recruitmentdomain.Recruitment{}).Where("activity_status='ACTIVE' AND moderation_status='NORMAL' AND recruit_status='OPEN' AND deadline>? AND EXISTS (SELECT 1 FROM team_availability v JOIN active_students a ON a.user_id=recruitments.owner_id WHERE v.id=recruitments.id AND v.remaining>0)", t)},
		{"asset_cleanup_failures", db.Model(&assetdomain.Asset{}).Where("delete_failures>0")},
	} {
		var count int64
		if err := q.db.Count(&count).Error; err != nil {
			return nil, err
		}
		result[q.name] = count
	}
	return result, nil
}
