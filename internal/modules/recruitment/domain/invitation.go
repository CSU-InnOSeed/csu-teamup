package domain

import (
	"csu-teamup/internal/shared"
	"regexp"
	"strings"
	"time"
)

type CardFields struct {
	Categories []string `json:"categories" gorm:"serializer:json;type:jsonb"`
	Project    string   `json:"project"`
	Role       string   `json:"role"`
	Skills     []string `json:"skills" gorm:"serializer:json;type:jsonb"`
	Hours      int      `json:"hours"`
	Goal       string   `json:"goal"`
	Intro      string   `json:"intro"`
	College    string   `json:"college"`
	Grade      string   `json:"grade"`
}

type TeamCard struct {
	UserID shared.ID `json:"user_id,string" gorm:"primaryKey;autoIncrement:false"`
	CardFields
	Enabled        bool       `json:"enabled"`
	Scope          string     `json:"scope"`
	VerificationID shared.ID  `json:"-"`
	Version        int        `json:"version"`
	ExpiresAt      *time.Time `json:"expires_at,omitempty" gorm:"index"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

var contactPattern = regexp.MustCompile(`(?i)\b1[3-9][0-9]{9}\b|[^\s@]+@[^\s@]+\.[^\s@]+|(?:微信号?|QQ|手机号|学号|weixin|wechat)\s*[:：=]?\s*[a-z0-9_-]{4,}`)

func (f *CardFields) Validate(publish bool) error {
	for field, limit := range map[*string]int{&f.Project: 80, &f.Role: 30, &f.Goal: 100, &f.Intro: 300, &f.College: 50, &f.Grade: 20} {
		*field = strings.TrimSpace(*field)
		if !shared.ValidLength(*field, 0, limit) || contactPattern.MatchString(*field) {
			return shared.Problem(422, "invalid_card")
		}
	}
	if f.Hours < 0 || f.Hours > 168 || len(f.Categories) > 6 || len(f.Skills) > 10 {
		return shared.ErrInvalid
	}
	if publish && (len(f.Categories) == 0 || (f.Role == "" && f.Project == "")) {
		return shared.Problem(422, "incomplete_card")
	}
	for i, v := range f.Skills {
		f.Skills[i] = strings.TrimSpace(v)
		if !shared.ValidLength(f.Skills[i], 1, 20) || contactPattern.MatchString(v) {
			return shared.Problem(422, "invalid_card")
		}
	}
	return nil
}

type Invitation struct {
	SourceID      shared.ID  `json:"source_id,string,omitempty" gorm:"not null;default:0"`
	RoleID        string     `json:"role_id,omitempty" gorm:"not null;default:''"`
	TermsVersion  int        `json:"-" gorm:"not null;default:1"`
	ID            shared.ID  `json:"id,string" gorm:"primaryKey;autoIncrement:false"`
	RecruitmentID shared.ID  `json:"recruitment_id,string" gorm:"index"`
	OwnerID       shared.ID  `json:"owner_id,string" gorm:"index"`
	UserID        shared.ID  `json:"user_id,string" gorm:"index"`
	Role          string     `json:"role"`
	Message       string     `json:"message"`
	Status        string     `json:"status"`
	Reason        string     `json:"reason,omitempty"`
	ExpiresAt     time.Time  `json:"expires_at" gorm:"index"`
	CreatedAt     time.Time  `json:"created_at"`
	DecidedAt     *time.Time `json:"decided_at,omitempty"`
}

func ContainsContact(value string) bool { return contactPattern.MatchString(value) }
