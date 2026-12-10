package domain

import (
	"regexp"
	"strings"

	"csu-teamup/internal/shared"
)

// Username is the public login identifier chosen during registration. It is
// matched case-insensitively, so students cannot register names differing only
// by letter case.
var usernamePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{2,19}$`)

func NormalizeUsername(input string) (string, error) {
	value := strings.TrimSpace(input)
	if !usernamePattern.MatchString(value) {
		return "", shared.Problem(422, "invalid_username")
	}
	return value, nil
}
