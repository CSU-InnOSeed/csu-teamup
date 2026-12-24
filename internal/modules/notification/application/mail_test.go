package application

import (
	"errors"
	"net/textproto"
	"testing"
	"time"

	"csu-teamup/internal/shared"
)

func TestMailSite(t *testing.T) {
	s := Service{Website: "https://students.example.org/"}
	if got := s.mailSite(verificationReview); got != "https://students.example.org" {
		t.Fatalf("same site review link: %q", got)
	}
	s.AdminWebsite = "https://ops.example.org/"
	if got := s.mailSite(verificationReview); got != "https://ops.example.org" {
		t.Fatalf("separate review site: %q", got)
	}
	if got := s.mailSite("APPLICATION"); got != "https://students.example.org" {
		t.Fatalf("student link: %q", got)
	}
}

func TestDeliveryOutcomes(t *testing.T) {
	for _, tc := range []struct {
		err     error
		attempt int
		status  string
	}{
		{nil, 1, "SENT"}, {shared.ErrMailUncertain, 1, "UNCERTAIN"}, {&textproto.Error{Code: 550}, 1, "FAILED"}, {errors.New("network"), 1, "RETRY"}, {errors.New("network"), 4, "FAILED"},
	} {
		if got := deliveryResult(tc.err, tc.attempt, time.Now())["status"]; got != tc.status {
			t.Fatal(got)
		}
	}
}
