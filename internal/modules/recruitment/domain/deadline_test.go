package domain

import (
	"testing"
	"time"
)

func TestRecruitmentDeadline(t *testing.T) {
	now := time.Date(2026, 12, 12, 8, 0, 0, 0, time.UTC)
	past, future := now.Add(-time.Hour), now.Add(time.Hour)
	limit := now.AddDate(0, 0, 90)
	later := limit.Add(time.Hour)
	zero := time.Time{}
	for _, tc := range []struct {
		name, kind     string
		start, end     *time.Time
		deadline, want time.Time
		invalid        bool
	}{
		{"starts now", "FIXED", &now, &future, zero, future, false},
		{"ongoing", "FIXED", &past, &future, now.Add(time.Minute), now.Add(time.Minute), false},
		{"at end", "FIXED", &past, &future, future, future, false},
		{"already ended", "FIXED", &past, &now, zero, zero, true},
		{"deadline now", "FIXED", &past, &future, now, zero, true},
		{"after end", "FIXED", &past, &future, future.Add(time.Second), zero, true},
		{"default capped", "FIXED", &now, &later, zero, limit, false},
		{"over limit", "FIXED", &now, &later, later, zero, true},
		{"recurring", "RECURRING", &past, nil, zero, now.AddDate(0, 0, 7), false},
		{"flexible", "FLEXIBLE", nil, nil, zero, now.AddDate(0, 0, 7), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := RecruitmentFields{Title: "测试活动", Description: "这是一个测试活动的说明", Location: "线上", LocationType: "ONLINE", Capacity: 3, Visibility: "PUBLIC", FeeType: "FREE", TimeType: tc.kind, TimeNote: "具体活动时间由队员协商", StartAt: tc.start, EndAt: tc.end, Deadline: tc.deadline}
			err := f.Validate("OTHER", now, zero, now, 1)
			if (err != nil) != tc.invalid || (err == nil && !f.Deadline.Equal(tc.want)) {
				t.Fatalf("deadline=%v err=%v", f.Deadline, err)
			}
		})
	}
}
