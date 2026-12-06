package domain

import (
	"regexp"
	"strings"

	"csu-teamup/internal/shared"
)

var mobile = regexp.MustCompile(`^(?:\+86)?(1[3-9][0-9]{9})$`)

func NormalizePhone(input string) (string, error) {
	g := mobile.FindStringSubmatch(strings.TrimSpace(input))
	if g == nil {
		return "", shared.ErrInvalid
	}
	return "+86" + g[1], nil
}

type ProfileChange struct {
	Nickname  *string    `json:"nickname"`
	AvatarID  *shared.ID `json:"avatar_id,string"`
	Bio       *string    `json:"bio"`
	Interests *[]string  `json:"interests"`
	Skills    *[]string  `json:"skills"`
}

func (u *User) UpdateProfile(in ProfileChange) error {
	if u.Status != "ACTIVE" {
		return shared.ErrForbidden
	}
	if in.Nickname != nil {
		n := strings.TrimSpace(*in.Nickname)
		if !shared.ValidLength(n, 2, 20) || mobile.MatchString(n) {
			return shared.ErrInvalid
		}
		u.Nickname = n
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
