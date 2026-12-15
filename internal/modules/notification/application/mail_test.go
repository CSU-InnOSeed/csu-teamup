package application

import (
	"errors"
	"net/textproto"
	"testing"
	"time"

	"csu-teamup/internal/shared"
)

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
