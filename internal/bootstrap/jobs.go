package bootstrap

import (
	"context"
	"errors"
	"log/slog"
	"time"

	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/gorm"
)

func (s Modules) RunJobs(ctx context.Context, log *slog.Logger) {
	// Run independently from both SMTP and waitlist deadlines.
	go func() {
		ticks := time.NewTicker(15 * time.Second)
		defer ticks.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticks.C:
				if err := s.Notification.DeliverQQ(ctx, shared.Now()); err != nil && ctx.Err() == nil {
					log.WarnContext(ctx, "QQ review delivery failed", "error_type", errorType(err))
				}
			}
		}
	}()
	// An SMTP timeout must not delay a waiting student's confirmation window.
	go func() {
		ticks := time.NewTicker(15 * time.Second)
		defer ticks.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticks.C:
				if err := s.Recruitment.MaintainWaitlists(s.Account.DB.WithContext(ctx)); err != nil && ctx.Err() == nil {
					log.WarnContext(ctx, "waitlist maintenance failed", "error_type", errorType(err))
				}
			}
		}
	}()
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		run, span := otel.Tracer("teamup.jobs").Start(ctx, "maintenance")
		if err := s.Maintain(run); err != nil && ctx.Err() == nil {
			span.SetStatus(codes.Error, "maintenance_failed")
			log.WarnContext(run, "maintenance failed", "error_type", errorType(err))
		}
		span.End()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func errorType(err error) string {
	var e *shared.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return "database_error"
}

func (s Modules) Maintain(ctx context.Context) error {
	t := shared.Now()
	db := s.Account.DB.WithContext(ctx)
	var combined error
	if err := s.Campus.MaintainVerifications(db, t); err != nil {
		combined = errors.Join(combined, err)
	}
	if err := s.Recruitment.MaintainWaitlists(db); err != nil {
		combined = errors.Join(combined, err)
	}
	if err := s.Recruitment.MaintainRecruitments(db, t); err != nil {
		combined = errors.Join(combined, err)
	}
	if err := s.Recruitment.MaintainFavorites(db, t); err != nil {
		combined = errors.Join(combined, err)
	}
	if err := s.Recruitment.MaintainCalendar(db, t); err != nil {
		combined = errors.Join(combined, err)
	}
	if err := s.Notification.Deliver(ctx, shared.Now()); err != nil {
		combined = errors.Join(combined, err)
	}
	if err := s.maintainPrivacy(db, t); err != nil {
		combined = errors.Join(combined, err)
	}
	for range 50 {
		worked, err := s.Asset.CleanAsset(ctx)
		if err != nil {
			return errors.Join(combined, err)
		}
		if !worked {
			break
		}
	}
	return combined
}

func (s Modules) maintainPrivacy(db *gorm.DB, t time.Time) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(storage.IdentityWriteLock).Error; err != nil {
			return err
		}
		for _, maintain := range []func(*gorm.DB, time.Time) error{
			s.Account.CompleteExpiredDeletions,
			s.Notification.PurgeExpired,
			s.Governance.PurgeExpired,
			s.Recruitment.PurgeExpired,
		} {
			if err := maintain(tx, t); err != nil {
				return err
			}
		}
		return nil
	})
}
