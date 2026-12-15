package application

import (
	"context"
	"database/sql"
	"time"

	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

type Measure struct {
	Sample  int64    `json:"sample"`
	Success int64    `json:"success"`
	Median  *float64 `json:"median_seconds,omitempty"`
}
type Decisions struct {
	Measure
	Resolved    int64    `json:"resolved"`
	P90         *float64 `json:"p90_seconds,omitempty"`
	Withdrawn   int64    `json:"withdrawn"`
	Invalidated int64    `json:"invalidated"`
	Pending     int64    `json:"pending"`
}
type ReturnVisits struct {
	Measure
	Ended       int64 `json:"ended"`
	Unavailable int64 `json:"unavailable"`
}
type InviteCounts struct {
	Measure
	Withdrawn int64 `json:"withdrawn"`
	Declined  int64 `json:"declined"`
	Expired   int64 `json:"expired"`
	Full      int64 `json:"full"`
}
type Delivery struct {
	Kind      string   `json:"kind"`
	Jobs      int64    `json:"jobs"`
	Attempted int64    `json:"attempted"`
	Sent      int64    `json:"sent"`
	Skipped   int64    `json:"skipped"`
	Failed    int64    `json:"failed"`
	Uncertain int64    `json:"uncertain"`
	P95       *float64 `json:"p95_seconds,omitempty"`
}
type SkipCount struct {
	Kind   string `json:"kind"`
	Reason string `json:"reason"`
	Total  int64  `json:"total"`
}
type PublishTimes struct {
	Category string   `json:"category"`
	Channel  string   `json:"channel"`
	Sample   int64    `json:"sample"`
	Median   *float64 `json:"median_seconds,omitempty"`
}
type WeeklyReport struct {
	From         string         `json:"from"`
	Through      string         `json:"through"`
	Today        string         `json:"today"`
	Recovery     Measure        `json:"recovery"`
	Applications Decisions      `json:"applications"`
	Resumes      ReturnVisits   `json:"resumes"`
	Deliveries   []Delivery     `json:"deliveries"`
	Skips        []SkipCount    `json:"skips"`
	Reports      Measure        `json:"reports"`
	Invitations  InviteCounts   `json:"invitations"`
	Results      Measure        `json:"with_results"`
	Empty        Measure        `json:"empty"`
	Matches      Measure        `json:"matches"`
	Direct       Measure        `json:"direct"`
	Approval     Measure        `json:"approval"`
	Attendance   Measure        `json:"attendance"`
	Publishing   []PublishTimes `json:"publishing"`
}

func weekRange(day string, now time.Time) (time.Time, time.Time, error) {
	tz := shared.Shanghai()
	today := now.In(tz)
	if day == "" {
		day = today.Format(time.DateOnly)
	}
	d, err := time.ParseInLocation(time.DateOnly, day, tz)
	if err != nil || d.After(today) {
		return time.Time{}, time.Time{}, shared.ErrInvalid
	}
	start := d.AddDate(0, 0, -(int(d.Weekday())+6)%7)
	if start.Before(today.AddDate(0, 0, -90)) {
		return time.Time{}, time.Time{}, shared.ErrInvalid
	}
	return start, start.AddDate(0, 0, 7), nil
}

// All queries share the same read snapshot and inclusive/exclusive Shanghai
// week. Return counts and distributions only. An empty sample has no rate.
func (s *Service) Weekly(ctx context.Context, day string) (WeeklyReport, error) {
	now := shared.Now()
	start, end, err := weekRange(day, now)
	if err != nil {
		return WeeklyReport{}, err
	}
	out := WeeklyReport{From: start.Format(time.DateOnly), Through: end.AddDate(0, 0, -1).Format(time.DateOnly), Today: now.In(shared.Shanghai()).Format(time.DateOnly), Deliveries: []Delivery{}, Skips: []SkipCount{}, Publishing: []PublishTimes{}}
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, q := range []struct {
			result    any
			statement string
			filters   []any
		}{
			{&out.Recovery, recoveryWeek, nil},
			{&out.Applications, applicationsWeek, nil},
			{&out.Resumes, resumeWeek, nil},
			{&out.Deliveries, deliveryWeek, nil},
			{&out.Skips, skipWeek, nil},
			{&out.Reports, reportWeek, nil},
			{&out.Invitations, invitationWeek, nil},
			{&out.Results, subscriptionWeek, []any{"RESULTS"}},
			{&out.Empty, subscriptionWeek, []any{"EMPTY"}},
			{&out.Matches, matchWeek, nil},
			{&out.Direct, vacancyWeek, []any{"DIRECT"}},
			{&out.Approval, vacancyWeek, []any{"APPLICATION"}},
			{&out.Attendance, attendanceWeek, nil},
			{&out.Publishing, publishWeek, nil},
		} {
			if err := tx.Raw(q.statement, append([]any{start, end}, q.filters...)...).Scan(q.result).Error; err != nil {
				return err
			}
		}
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return out, err
}
