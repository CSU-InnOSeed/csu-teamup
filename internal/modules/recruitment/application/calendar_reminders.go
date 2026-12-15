package application

import (
	"context"
	"errors"
	"time"

	notify "csu-teamup/internal/modules/notification/domain"
	"csu-teamup/internal/modules/recruitment/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func calendarPreferences(tx *gorm.DB, user shared.ID) (domain.CalendarPreferences, error) {
	var p domain.CalendarPreferences
	err := tx.Take(&p, "user_id=?", user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.CalendarPreferences{UserID: user, Day: true, Short: true}, nil
	}
	return p, err
}

func (s *Service) CalendarPreferences(ctx context.Context, user shared.ID) (domain.CalendarPreferences, error) {
	return calendarPreferences(s.DB.WithContext(ctx), user)
}

func (c Commands) SetCalendarPreferences(user shared.ID, in domain.CalendarPreferences) (domain.CalendarPreferences, error) {
	if _, err := c.service.Account.LockUserStatus(c.tx, user); err != nil {
		return in, err
	}
	p, err := calendarPreferences(c.tx, user)
	if err != nil {
		return p, err
	}
	if p.Version != in.Version {
		return p, shared.ErrVersion
	}
	now := shared.Now()
	if in.Day && !p.Day {
		p.DayEnabledAt = &now
	}
	if in.Short && !p.Short {
		p.ShortEnabledAt = &now
	}
	p.Day, p.Short = in.Day, in.Short
	p.Version++
	if err := c.tx.Save(&p).Error; err != nil {
		return p, err
	}
	return p, nil
}

// A version change, a different membership or a recent return from leave
// cannot retroactively create a reminder for a time that has already passed.
func (s *Service) MaintainCalendar(db *gorm.DB, at time.Time) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(storage.TeamWriteLock).Error; err != nil {
			return err
		}
		for _, hours := range []int{24, 2} {
			end := at.Add(time.Duration(hours) * time.Hour)
			var teams []domain.Recruitment
			err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
				Where(`activity_status='ACTIVE' AND moderation_status='NORMAL' AND EXISTS(
    SELECT 1 FROM occurrences o WHERE o.recruitment_id=recruitments.id AND o.status='SCHEDULED' AND o.start_at>? AND o.start_at<=?)`, end.Add(-2*time.Minute), end).
				Order("id").Find(&teams).Error
			if err != nil {
				return err
			}
			for _, r := range teams {
				var recipients []struct {
					OccurrenceID, MembershipID, UserID shared.ID
					Version                            int
					StartAt                            time.Time
				}
				pref := "COALESCE(p.day,true) AND (p.day_enabled_at IS NULL OR p.day_enabled_at<=o.start_at-interval '24 hours')"
				if hours == 2 {
					pref = "COALESCE(p.short,true) AND (p.short_enabled_at IS NULL OR p.short_enabled_at<=o.start_at-interval '2 hours')"
				}
				err := tx.Raw(`SELECT o.id AS occurrence_id,o.start_at,o.version,m.id AS membership_id,m.user_id
    FROM occurrences o JOIN memberships m ON m.recruitment_id=o.recruitment_id AND m.left_at IS NULL
    JOIN users u ON u.id=m.user_id AND u.status='ACTIVE'
    LEFT JOIN calendar_preferences p ON p.user_id=m.user_id
    LEFT JOIN attendances a ON a.occurrence_id=o.id AND a.membership_id=m.id AND a.schedule_version=o.version
    WHERE o.recruitment_id=? AND o.status='SCHEDULED' AND o.start_at>? AND o.start_at<=?
    AND coalesce(a.status,'PENDING')<>'LEAVE' AND GREATEST(m.joined_at,o.updated_at,a.resumed_at)<=o.start_at-?*interval '1 hour' AND `+pref,
					r.ID, end.Add(-2*time.Minute), end, hours).Scan(&recipients).Error
				if err != nil {
					return err
				}
				for _, row := range recipients {
					reminder := domain.StartReminder{UserID: row.UserID, MembershipID: row.MembershipID, OccurrenceID: row.OccurrenceID, ScheduleVersion: row.Version, Hours: hours, DueAt: row.StartAt.Add(-time.Duration(hours) * time.Hour), CreatedAt: at}
					res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&reminder)
					if res.Error != nil {
						return res.Error
					}
					if res.RowsAffected == 0 {
						continue
					}
					if err := s.Notification.Notify(tx, row.UserID, "ACTIVITY_START", row.OccurrenceID, r.ID); err != nil {
						return err
					}
				}
			}
		}
		return nil
	})
}

func (s *Service) calendarMail(tx *gorm.DB, j notify.MailTask, now time.Time) (bool, error) {
	o, r, m, err := memberOccurrence(tx, j.UserID, j.Reference)
	if errors.Is(err, shared.ErrMissing) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if r.ActivityStatus != "ACTIVE" || m.JoinedAt.After(j.CreatedAt) || o.UpdatedAt.After(j.CreatedAt) || !o.StartAt.After(now) {
		return false, nil
	}
	if j.Kind == "OCCURRENCE_CANCELLED" {
		return o.Status == "CANCELLED", nil
	}
	if o.Status != "SCHEDULED" {
		return false, nil
	}
	if j.Kind == "ACTIVITY_START" {
		var leave int64
		if err := tx.Model(&domain.Attendance{}).Where("occurrence_id=? AND membership_id=? AND schedule_version=? AND status='LEAVE'", o.ID, m.ID, o.Version).Count(&leave).Error; err != nil || leave != 0 {
			return false, err
		}
		p, err := calendarPreferences(tx, j.UserID)
		if err != nil {
			return false, err
		}
		if j.CreatedAt.Before(o.StartAt.Add(-2 * time.Hour)) {
			return p.Day && (p.DayEnabledAt == nil || p.DayEnabledAt.Before(j.CreatedAt)), nil
		}
		return p.Short && (p.ShortEnabledAt == nil || p.ShortEnabledAt.Before(j.CreatedAt)), nil
	}
	return true, nil
}
