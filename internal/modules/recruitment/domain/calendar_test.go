package domain

import (
	"csu-teamup/internal/shared"
	"testing"
	"time"
)

func TestWeeklySchedule(t *testing.T) {
	start := time.Date(2027, 1, 4, 0, 30, 0, 0, shared.Shanghai()).UTC()
	end := start.Add(time.Hour)
	f := RecruitmentFields{TimeType: "WEEKLY", StartAt: &start, EndAt: &end, RepeatUntil: "2027-01-18", Weekday: 1}
	dates, err := f.Schedule()
	if err != nil || len(dates) != 3 || !dates[2].StartAt.Equal(start.AddDate(0, 0, 14)) {
		t.Fatalf("inclusive Monday local midnight: %v %v", dates, err)
	}
	for _, n := range []int{1, 2, 26, 27} {
		f.RepeatUntil = start.In(shared.Shanghai()).AddDate(0, 0, 7*(n-1)).Format(time.DateOnly)
		got, err := f.Schedule()
		if n <= 26 && (err != nil || len(got) != n) || n == 27 && err == nil {
			t.Fatalf("count %d: %v %v", n, got, err)
		}
	}
	f.RepeatUntil = "2027-01-03"
	if _, err := f.Schedule(); err == nil {
		t.Fatal("backwards repeat accepted")
	}
	f.RepeatUntil = "2027-01-04"
	f.Weekday = 7
	if _, err := f.Schedule(); err == nil {
		t.Fatal("wrong weekday accepted")
	}
	f.Weekday = 1
	end = start.AddDate(0, 0, 1)
	if _, err := f.Schedule(); err == nil {
		t.Fatal("weekly crossing midnight accepted")
	}
	f.TimeType = "FIXED"
	if dates, err := f.Schedule(); err != nil || len(dates) != 1 {
		t.Fatal("cross-day fixed slot rejected")
	}
	for _, kind := range []string{"FLEXIBLE", "RECURRING"} {
		f.TimeType = kind
		if dates, err := f.Schedule(); err != nil || len(dates) != 0 {
			t.Fatal("text time cannot generate dated slots")
		}
	}
}

func TestAdjacentSlotsAreFree(t *testing.T) {
	first := Slot{StartAt: time.Unix(0, 0), EndAt: time.Unix(60, 0)}
	second := Slot{StartAt: first.EndAt, EndAt: time.Unix(200, 0)}
	if first.Overlaps(second) || second.Overlaps(first) {
		t.Fatal("adjacent slots overlap")
	}
	second.StartAt = second.StartAt.Add(-time.Second)
	if !first.Overlaps(second) || !second.Overlaps(first) {
		t.Fatal("missing overlap")
	}
}
