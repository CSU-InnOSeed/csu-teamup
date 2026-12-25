package bootstrap_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"csu-teamup/internal/bootstrap"
	notification "csu-teamup/internal/modules/notification/application"
	"csu-teamup/internal/modules/notification/domain"
	"csu-teamup/internal/platform"
	"csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/platform/security"
	"csu-teamup/internal/shared"
)

type reviewRecorder struct {
	messages, recipients []string
	err                  error
}

func (r *reviewRecorder) AppID() string { return "1234" }
func (r *reviewRecorder) WaitGroup(_ context.Context, command string, ready func() error) (string, error) {
	if !strings.HasPrefix(command, "绑定 ") {
		return "", errors.New("missing command")
	}
	return "test_group_private", ready()
}
func (r *reviewRecorder) Send(_ context.Context, group, message string) error {
	if group != "test_group_private" {
		return errors.New("unbound group")
	}
	r.messages = append(r.messages, message)
	return r.err
}
func (r *reviewRecorder) SendNotice(_ context.Context, to, subject, body string) error {
	r.recipients = append(r.recipients, to)
	return nil
}

func TestQQReview(t *testing.T) {
	if *testConfig == "" {
		t.Skip("pass -teamup.test-config for disposable PostgreSQL")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := platform.LoadConfig(*testConfig, false)
	check(err)
	db, err := postgres.OpenPostgres(cfg.Postgres)
	check(err)
	pool, err := db.DB()
	check(err)
	defer pool.Close()
	ctx := t.Context()
	check(bootstrap.Migrate(ctx, db))
	t.Run("upgrade preserves paused mail", func(t *testing.T) {
		legacy := db.Begin()
		defer legacy.Rollback()
		for _, sql := range []string{
			"CREATE SCHEMA qq_review_upgrade_test",
			"SET LOCAL search_path = qq_review_upgrade_test",
			"CREATE TABLE schema_versions(version integer PRIMARY KEY)",
			"INSERT INTO schema_versions VALUES (24)",
			"CREATE TABLE review_mail_settings(id bigint PRIMARY KEY, enabled boolean NOT NULL, version bigint NOT NULL)",
			"INSERT INTO review_mail_settings VALUES (1,false,9)",
		} {
			if err := legacy.Exec(sql).Error; err != nil {
				t.Fatal(err)
			}
		}
		if err := bootstrap.Migrate(ctx, legacy); err != nil {
			t.Fatal(err)
		}
		var old domain.ReviewMailSetting
		if err := legacy.Take(&old, "id=1").Error; err != nil || old.Enabled || old.Version != 9 || old.QQEnabled {
			t.Fatal("channel settings changed during migration", err)
		}
	})
	tx := db.Begin()
	check(tx.Error)
	defer tx.Rollback()
	// Temporary tables shadow the real names on this transaction's connection.
	check(tx.Exec("CREATE TEMP TABLE verifications (id bigint primary key,status text) ON COMMIT DROP").Error)
	check(tx.Exec("CREATE TEMP TABLE mail_tasks (LIKE public.mail_tasks INCLUDING ALL) ON COMMIT DROP").Error)
	check(tx.Exec("CREATE TEMP TABLE review_mail_settings (LIKE public.review_mail_settings INCLUDING ALL) ON COMMIT DROP").Error)
	check(tx.Create(&domain.ReviewMailSetting{ID: 1, Version: 1, Enabled: true}).Error)
	r := &reviewRecorder{}
	var seq shared.ID
	s := &notification.Service{DB: tx, Cipher: security.Cipher{Key: bytes.Repeat([]byte{3}, 32)},
		ID: func() shared.ID { seq++; return seq }, QQ: r, Mailer: r, VerificationReviewers: []string{"one@example.org", "two@example.org", "three@example.org", "four@example.org", "five@example.org"}}
	day := time.Now().In(shared.Shanghai()).AddDate(0, 0, 1)
	now := time.Date(day.Year(), day.Month(), day.Day(), 10, 0, 0, 0, day.Location())
	submit := func(id shared.ID) {
		t.Helper()
		check(tx.Exec("INSERT INTO verifications VALUES (?, 'PENDING')", id).Error)
		check(s.EnqueueVerificationReview(tx, id))
		check(s.EnqueueVerificationReview(tx, id))
	}
	count := func(status string, want int64) {
		t.Helper()
		var n int64
		check(tx.Model(&domain.MailTask{}).Where("status=?", status).Count(&n).Error)
		if n != want {
			t.Fatalf("%s got %d want %d", status, n, want)
		}
	}
	if _, err := s.StartReviewQQ(tx, 1, now.Add(-6*time.Hour)); !errors.Is(err, domain.ErrQQQuiet) {
		t.Fatal("quiet hours ignored", err)
	}
	first, err := s.StartReviewQQ(tx, 1, now)
	check(err)
	second, err := s.StartReviewQQ(tx, first.Version, now)
	check(err)
	s.ListenReviewQQ(first)
	if len(r.messages) != 0 {
		t.Fatal("obsolete binding sent message")
	}
	s.ListenReviewQQ(second)
	if len(r.messages) != 1 {
		t.Fatal("missing test code")
	}
	code := regexp.MustCompile(`确认码 ([A-Z0-9]{6})`).FindStringSubmatch(r.messages[0])
	if len(code) != 2 {
		t.Fatal("invalid test message")
	}
	state, err := s.ReviewMail(tx)
	check(err)
	wire, err := json.Marshal(state)
	check(err)
	if !state.Enabled || state.QQEnabled || state.QQState != "confirm" || strings.Contains(string(wire), code[1]) ||
		strings.Contains(string(wire), "private") || strings.Contains(string(wire), "qq_group") || strings.Contains(string(wire), "qq_proof") {
		t.Fatal("unsafe handoff")
	}
	if _, err = s.ActivateReviewQQ(tx, state.Version, "!!!!!!", shared.Now()); err == nil {
		t.Fatal("wrong code accepted")
	}
	if _, err = s.ActivateReviewQQ(tx, state.Version, code[1], shared.Now().Add(6*time.Minute)); err == nil {
		t.Fatal("expired code accepted")
	}
	submit(1)
	count("QUEUED", 5)
	state, err = s.ActivateReviewQQ(tx, state.Version, code[1], shared.Now())
	check(err)
	if !state.QQEnabled || state.Enabled {
		t.Fatal("both channels enabled")
	}
	count("QUEUED", 0)
	count("QQ_WAIT", 1)
	check(s.DeliverQQ(ctx, now))
	check(s.DeliverQQ(ctx, now))
	submit(2)
	submit(3)
	submit(4)
	check(tx.Exec("UPDATE verifications SET status='WITHDRAWN' WHERE id=3").Error)
	check(s.DeliverQQ(ctx, now.Add(4*time.Minute)))
	if len(r.messages) != 2 {
		t.Fatal("duplicate or premature send", r.messages)
	}
	check(s.DeliverQQ(ctx, now.Add(5*time.Minute)))
	if len(r.messages) != 3 || !strings.Contains(r.messages[2], "新增待审 2 份，当前共 3 份") {
		t.Fatal("invalid digest", r.messages)
	}
	submit(5)
	check(tx.Exec("UPDATE verifications SET status='APPROVED' WHERE id=5").Error)
	check(s.DeliverQQ(ctx, now.Add(10*time.Minute)))
	if len(r.messages) != 3 {
		t.Fatal("already handled digest sent")
	}
	submit(6)
	submit(7)
	r.err = errors.New("temporarily unavailable")
	for _, m := range []int{11, 12, 14} {
		check(s.DeliverQQ(ctx, now.Add(time.Duration(m)*time.Minute)))
	}
	count("QUEUED", 1)
	check(s.Deliver(ctx, now.Add(15*time.Minute)))
	if len(r.messages) != 6 || len(r.recipients) != 1 || r.recipients[0] != "one@example.org" {
		t.Fatal("unexpected backup", r.recipients)
	}
	r.err = nil
	submit(8)
	night := now.Add(15 * time.Hour)
	check(s.DeliverQQ(ctx, night))
	if len(r.messages) != 6 {
		t.Fatal("sent during quiet hours")
	}
	check(s.DeliverQQ(ctx, night.Add(5*time.Hour)))
	if len(r.messages) != 7 {
		t.Fatal("missed morning summary")
	}
	// Treat an uncertain send as potentially delivered. Don't retry it on QQ,
	// and cancel the one backup email if the application is already resolved.
	submit(11)
	r.err = domain.ErrQQUncertain
	check(s.DeliverQQ(ctx, night.Add(6*time.Hour)))
	count("QUEUED", 1)
	check(tx.Exec("UPDATE verifications SET status='APPROVED' WHERE id=11").Error)
	check(s.Deliver(ctx, night.Add(7*time.Hour)))
	check(s.DeliverQQ(ctx, night.Add(7*time.Hour)))
	if len(r.recipients) != 1 || len(r.messages) != 8 {
		t.Fatal("duplicate or late backup")
	}
	submit(9)
	state, err = s.SetReviewMail(tx, true, state.Version)
	check(err)
	if state.QQEnabled || !state.Enabled || len(state.QQGroup) != 0 {
		t.Fatal("restore failed")
	}
	count("QQ_WAIT", 0)
	submit(10)
	count("QUEUED", 5)
}
