package domain

import (
	"testing"
	"time"
)

func TestSeatBalanceAndOfferBoundary(t *testing.T) {
	now := time.Now()
	r := Recruitment{RecruitmentFields: RecruitmentFields{Capacity: 4, ExternalCount: 1, Deadline: now.Add(time.Hour)}, MemberCount: 2, Reserved: 1, ActivityStatus: "ACTIVE", RecruitStatus: "OPEN"}
	if r.StateAt(now) != "FULL" || r.Remaining() != 0 {
		t.Fatal("held seat leaked")
	}
	r.Reserved = 0
	if r.Remaining() != 1 || r.StateAt(now) != "OPEN" {
		t.Fatal("free seat hidden")
	}
	end := r.ConfirmUntil(now)
	if end.Sub(now) != 30*time.Minute {
		t.Fatal("wrong default window")
	}
	r.Deadline = now.Add(time.Second)
	end = r.ConfirmUntil(now)
	w := WaitEntry{Status: "OFFERED", ActionID: 123, ExpiresAt: &end}
	if !w.CanAccept(123, now) || w.CanAccept(123, end) || w.CanAccept(122, now) {
		t.Fatal("deadline or stale offer")
	}
}
