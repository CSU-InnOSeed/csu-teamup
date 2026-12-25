package domain

import (
	"testing"
	"time"

	"csu-teamup/internal/shared"
)

func TestApprovalExpiry(t *testing.T) {
	now := time.Date(2026, 12, 25, 9, 0, 0, 0, shared.Shanghai())
	expired := now.AddDate(0, 0, -1)
	today := time.Date(2026, 12, 25, 23, 59, 59, 0, shared.Shanghai())
	short := now.AddDate(0, 1, 0)
	long := now.AddDate(2, 0, 0)
	for _, tc := range []struct {
		name            string
		card, requested *time.Time
		want            time.Time
		code            string
	}{
		{"expired card cannot be extended by approval", &expired, &long, time.Time{}, "verification_card_expired"},
		{"expiry at review time", &now, nil, time.Time{}, "verification_card_expired"},
		{"invalid manual limit", &long, &expired, time.Time{}, "invalid_verification_valid_until"},
		{"last day is still valid", &today, &long, today, ""},
		{"manual limit", &long, &short, short, ""},
		{"policy limit", &long, &long, now.AddDate(1, 0, 0), ""},
		{"no card date", nil, nil, now.AddDate(1, 0, 0), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := Verification{ValidityMonths: 12, CardExpiresAt: tc.card}
			until, err := v.ApprovalExpiry(now, tc.requested)
			if tc.code != "" {
				if p, ok := err.(*shared.Error); !ok || p.Status != 422 || p.Code != tc.code {
					t.Fatalf("want 422 %s, got %v", tc.code, err)
				}
				return
			}
			if err != nil || !until.Equal(tc.want) {
				t.Fatalf("got %v, %v; want %v", until, err, tc.want)
			}
		})
	}
}
