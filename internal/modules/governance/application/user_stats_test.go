package application

import (
	"testing"
	"time"

	"csu-teamup/internal/shared"
)

func TestUserStatsPeriods(t *testing.T) {
	now := time.Date(2026, 12, 31, 16, 0, 0, 0, time.UTC).In(shared.Shanghai())
	empty := summarizeUsers(now, nil)
	if empty.Daily[0].Date != "2026-12-03" || empty.Daily[29].Date != "2027-01-01" {
		t.Fatalf("incorrect Shanghai dates: %v", empty.Daily)
	}
	for i, day := range empty.Daily {
		if day.Count != 0 || day.Date != now.AddDate(0, 0, i-29).Format(time.DateOnly) {
			t.Fatalf("incorrect empty day %d: %+v", i, day)
		}
	}

	// The database may return non-contiguous days in any order.
	buckets := []registrationBucket{
		{DaysAgo: 60, Registrations: 100, CurrentUsers: 97, VerifiedUsers: 42},
		{DaysAgo: 0, Registrations: 3, CurrentUsers: 3, VerifiedUsers: 1},
		{DaysAgo: 1, Registrations: 5, ThroughTime: 1},
		{DaysAgo: 6, Registrations: 4},
		{DaysAgo: 7, Registrations: 9, ThroughTime: 2},
		{DaysAgo: 13, Registrations: 8},
		{DaysAgo: 14, Registrations: 7},
		{DaysAgo: 29, Registrations: 6},
		{DaysAgo: 30, Registrations: 5, ThroughTime: 3},
		{DaysAgo: 59, Registrations: 4},
	}
	got := summarizeUsers(now, buckets)
	if got.Total != 100 || got.Verified != 43 ||
		got.Today != (RegistrationPeriod{Count: 3, Previous: 1}) ||
		got.Last7Days != (RegistrationPeriod{Count: 12, Previous: 10}) ||
		got.Last30Days != (RegistrationPeriod{Count: 42, Previous: 7}) {
		t.Fatalf("incorrect periods: %+v", got)
	}
	if got.Daily[0].Count != 6 || got.Daily[27].Count != 0 || got.Daily[29].Count != 3 {
		t.Fatalf("incorrect trend: %v", got.Daily)
	}
}
