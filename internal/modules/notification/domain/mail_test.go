package domain

import (
	"csu-teamup/internal/shared"
	"testing"
	"time"
)

func TestPreferences(t *testing.T) {
	p := Defaults()
	if p.Validate() != nil || !p.Enabled("APPLICATION_ACCEPTED") || !p.Enabled("VERIFICATION_APPROVED") || !p.Enabled("RECRUITMENT_CANCEL") || p.Enabled("CHAT_UNREAD") || p.Enabled("INVITATION_PENDING") || p.Enabled("UNKNOWN") {
		t.Fatal("unexpected defaults")
	}
	p.Quiet = true
	for _, v := range []struct{ hour, day, want int }{{21, 1, 21}, {22, 2, 8}, {23, 2, 8}, {0, 1, 8}, {7, 1, 8}, {8, 1, 8}} {
		at := time.Date(2026, 12, 1, v.hour, 0, 0, 0, shared.Shanghai())
		got := p.Next("APPLICATION_ACCEPTED", at).In(shared.Shanghai())
		if got.Day() != v.day || got.Hour() != v.want || !p.Next("PASSWORD_RESET", at).Equal(at) {
			t.Fatalf("hour %d -> %v", v.hour, got)
		}
	}
	p.From, p.Until = "12:00", "13:00"
	if got := p.Next("VERIFICATION_REJECTED", time.Date(2026, 12, 1, 12, 20, 0, 0, shared.Shanghai())); got.In(shared.Shanghai()).Hour() != 13 {
		t.Fatal(got)
	}
	p.From = "25:00"
	if p.Validate() == nil {
		t.Fatal("invalid time")
	}
}
