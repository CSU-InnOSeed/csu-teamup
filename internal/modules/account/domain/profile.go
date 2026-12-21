package domain

import (
	"net/mail"
	"regexp"
	"strings"
	"time"

	"csu-teamup/internal/shared"
)

var mobile = regexp.MustCompile(`^(?:\+86)?(1[3-9][0-9]{9})$`)
var emailAddress = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

func NormalizePhone(input string) (string, error) {
	g := mobile.FindStringSubmatch(strings.TrimSpace(input))
	if g == nil {
		return "", shared.ErrInvalid
	}
	return "+86" + g[1], nil
}

func NormalizeEmail(input string) (string, error) {
	value := strings.ToLower(strings.TrimSpace(input))
	if len(value) > 254 || !emailAddress.MatchString(value) {
		return "", shared.ErrInvalid
	}
	for _, r := range value {
		if r < 32 || r > 126 {
			return "", shared.ErrInvalid
		}
	}
	address, err := mail.ParseAddress(value)
	if err != nil || address.Address != value || address.Name != "" {
		return "", shared.ErrInvalid
	}
	return value, nil
}

type ProfileChange struct {
	Nickname  *string    `json:"nickname"`
	AvatarID  *shared.ID `json:"avatar_id,string"`
	Bio       *string    `json:"bio"`
	Interests *[]string  `json:"interests"`
	Skills    *[]string  `json:"skills"`
}

func ValidNickname(n string) bool {
	return shared.ValidLength(n, 2, 20) && !mobile.MatchString(n)
}

var beijing = time.FixedZone("CST", 8*3600)

func (u *User) ChangeNickname(raw string, now time.Time) error {
	n := strings.TrimSpace(raw)
	if u.Status != "ACTIVE" {
		return shared.ErrForbidden
	}
	if n == u.Nickname {
		return nil
	}
	if !ValidNickname(n) {
		return shared.Problem(422, "invalid_nickname")
	}
	if u.NicknameNextAt != nil && now.Before(*u.NicknameNextAt) {
		return shared.Problem(409, "nickname_week_limit")
	}
	local := now.In(beijing)
	next := time.Date(local.Year(), local.Month(), local.Day()+7-(int(local.Weekday())+6)%7, 0, 0, 0, 0, beijing)
	u.Nickname = n
	u.NicknameNextAt = &next
	return nil
}

func (u *User) UpdateProfile(in ProfileChange) error {
	if u.Status != "ACTIVE" {
		return shared.ErrForbidden
	}
	if in.Nickname != nil {
		if err := u.ChangeNickname(*in.Nickname, shared.Now()); err != nil {
			return err
		}
	}
	if in.Bio != nil {
		if !shared.ValidLength(*in.Bio, 0, 200) {
			return shared.ErrInvalid
		}
		u.Bio = *in.Bio
	}
	for _, item := range []struct {
		input  *[]string
		output *[]string
	}{{in.Interests, &u.Interests}, {in.Skills, &u.Skills}} {
		if item.input == nil {
			continue
		}
		if len(*item.input) > 5 {
			return shared.ErrInvalid
		}
		for _, tag := range *item.input {
			if !shared.ValidLength(strings.TrimSpace(tag), 1, 15) {
				return shared.ErrInvalid
			}
		}
		*item.output = *item.input
	}
	return nil
}
