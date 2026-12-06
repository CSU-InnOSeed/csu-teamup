package domain

import (
	"time"

	"csu-teamup/internal/shared"
)

func (v Verification) CheckDecision(action string, version int, at time.Time) error {
	if v.Status != "PENDING" {
		return shared.ErrState
	}
	if version != v.Version {
		return shared.ErrVersion
	}
	if action != "WITHDRAWN" && !at.Before(v.ReviewBy) {
		return shared.Problem(409, "review_timed_out")
	}
	return nil
}

func (v Verification) ApprovalExpiry(at time.Time, requested *time.Time) (time.Time, error) {
	until := at.AddDate(0, v.ValidityMonths, 0)
	if v.CardExpiresAt != nil {
		until = shared.Earlier(until, *v.CardExpiresAt)
	}
	if requested != nil {
		until = shared.Earlier(until, *requested)
	}
	if !until.After(at) {
		return time.Time{}, shared.ErrInvalid
	}
	return until, nil
}
