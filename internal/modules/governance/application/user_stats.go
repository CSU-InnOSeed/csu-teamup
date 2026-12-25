package application

import (
	"context"
	"time"

	"csu-teamup/internal/shared"
)

type RegistrationPeriod struct {
	Count    int64 `json:"count"`
	Previous int64 `json:"previous"`
}

type RegistrationDay struct {
	Date  string `json:"date"`
	Count int64  `json:"count"`
}

type UserStats struct {
	AsOf       time.Time           `json:"as_of"`
	Total      int64               `json:"total"`
	Verified   int64               `json:"verified"`
	Today      RegistrationPeriod  `json:"today"`
	Last7Days  RegistrationPeriod  `json:"last_7d"`
	Last30Days RegistrationPeriod  `json:"last_30d"`
	Daily      [30]RegistrationDay `json:"daily"`
}

type registrationBucket struct {
	DaysAgo, Registrations, ThroughTime, CurrentUsers, VerifiedUsers int64
}

// One snapshot for the whole chart. Accounts older than both 30-day windows
// share one bucket. Deletion changes the current headcount, not past sign-ups.
func (s *Service) UserStats(ctx context.Context) (UserStats, error) {
	now := shared.Now().In(shared.Shanghai()).Truncate(time.Microsecond)
	var buckets []registrationBucket
	err := s.DB.WithContext(ctx).Raw(`
		WITH snapshot AS (SELECT ?::timestamptz AS cutoff)
		SELECT least(60, (cutoff AT TIME ZONE 'Asia/Shanghai')::date -
		                 (u.created_at AT TIME ZONE 'Asia/Shanghai')::date) AS days_ago,
		       count(*) AS registrations,
		       count(*) FILTER (WHERE (u.created_at AT TIME ZONE 'Asia/Shanghai')::time <=
		                              (cutoff AT TIME ZONE 'Asia/Shanghai')::time) AS through_time,
		       count(*) FILTER (WHERE u.status <> 'DELETED') AS current_users,
		       count(*) FILTER (WHERE u.id IN (SELECT user_id FROM active_students)) AS verified_users
		FROM users u CROSS JOIN snapshot
		WHERE NOT u.is_test AND u.created_at <= cutoff
		GROUP BY 1`, now).Scan(&buckets).Error
	if err != nil {
		return UserStats{}, err
	}
	return summarizeUsers(now, buckets), nil
}

func summarizeUsers(now time.Time, buckets []registrationBucket) UserStats {
	out := UserStats{AsOf: now}
	for i := range out.Daily {
		out.Daily[i].Date = now.AddDate(0, 0, i-29).Format(time.DateOnly)
	}
	for _, b := range buckets {
		out.Total += b.CurrentUsers
		out.Verified += b.VerifiedUsers
		if b.DaysAgo < 30 {
			out.Daily[29-b.DaysAgo].Count = b.Registrations
		}
		out.Today.add(b, 1)
		out.Last7Days.add(b, 7)
		out.Last30Days.add(b, 30)
	}
	return out
}

// Compare partial days fairly: the last day of each previous period ends
// at the same local time as today. All earlier days count in full.
func (p *RegistrationPeriod) add(b registrationBucket, days int64) {
	switch {
	case b.DaysAgo < days:
		p.Count += b.Registrations
	case b.DaysAgo == days:
		p.Previous += b.ThroughTime
	case b.DaysAgo < 2*days:
		p.Previous += b.Registrations
	}
}
