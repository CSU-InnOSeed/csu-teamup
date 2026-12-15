package shared

import (
	"errors"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"
)

// ID is encoded as a decimal string in API models to preserve JavaScript precision.
type ID int64

type Error struct {
	Status int
	Code   string
	Retry  int64
}

func (e *Error) Error() string { return e.Code }

func Problem(status int, code string) *Error { return &Error{Status: status, Code: code} }

var (
	ErrMailUncertain = errors.New("mail acceptance not confirmed")
	ErrMissing       = Problem(404, "not_accessible")
	ErrAuth          = Problem(401, "authentication_required")
	ErrForbidden     = Problem(403, "forbidden")
	ErrCampus        = Problem(403, "campus_verification_required")
	ErrVersion       = Problem(409, "version_conflict")
	ErrState         = Problem(409, "state_conflict")
	ErrFull          = Problem(409, "recruitment_full")
	ErrInvalid       = Problem(422, "invalid_fields")
	ErrUnavailable   = Problem(503, "dependency_unavailable")
)

func Now() time.Time { return time.Now().UTC() }

func Number[T ~int64](n T) string { return strconv.FormatInt(int64(n), 10) }

func ValidLength(s string, low, high int) bool {
	n := utf8.RuneCountInString(s)
	return n >= low && n <= high
}

func OneOf(value string, values ...string) bool { return slices.Contains(values, value) }

func ParseID(raw string) (ID, error) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, ErrInvalid
	}
	return ID(id), nil
}

func ParseIDs(raw []string) ([]ID, error) {
	ids := make([]ID, 0, len(raw))
	for _, v := range raw {
		id, err := ParseID(v)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func Earlier(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
