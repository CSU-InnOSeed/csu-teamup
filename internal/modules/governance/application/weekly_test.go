package application

import (
	"testing"
	"time"
)

// Week selection must not depend on the database or operator's local timezone.
func TestWeekRange(t *testing.T) {
	monday := time.Date(2026, 12, 27, 16, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		day         string
		now         time.Time
		from, until string
	}{
		{"", monday.Add(-time.Nanosecond), "2026-12-21", "2026-12-28"},
		{"", monday, "2026-12-28", "2027-01-04"},
		{"2027-01-03", monday.AddDate(0, 0, 6), "2026-12-28", "2027-01-04"},
		{"2026-10-05", monday, "2026-10-05", "2026-10-12"},
		{"2026-09-30", monday, "", ""},
		{"2026-12-29", monday, "", ""},
		{"2026-12-28T00:00:00+08:00", monday, "", ""},
		{"2026-11-31", monday, "", ""},
	} {
		from, until, err := weekRange(tc.day, tc.now)
		if tc.from == "" {
			if err == nil {
				t.Errorf("unexpectedly accepted %q", tc.day)
			}
			continue
		}
		_, offset := from.Zone()
		if err != nil || from.Format(time.DateOnly) != tc.from || until.Format(time.DateOnly) != tc.until || from.Hour() != 0 || from.Weekday() != time.Monday || offset != 8*3600 || until.Sub(from) != 7*24*time.Hour {
			t.Errorf("%q got [%v,%v) err=%v", tc.day, from, until, err)
		}
	}
}
