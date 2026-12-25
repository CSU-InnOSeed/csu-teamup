package domain

import (
	"csu-teamup/internal/shared"
	"time"
)

type Preferences struct {
	UserID        shared.ID `json:"-" gorm:"primaryKey;autoIncrement:false"`
	Verification  bool      `json:"verification"`
	Results       bool      `json:"results"`
	Schedule      bool      `json:"schedule"`
	Applications  bool      `json:"applications"`
	Chat          bool      `json:"chat"`
	Invitations   bool      `json:"invitations"`
	Offers        bool      `json:"offers"`
	Favorites     bool      `json:"favorites"`
	Subscriptions bool      `json:"subscriptions"`
	Starts        bool      `json:"starts"`
	Quiet         bool      `json:"quiet"`
	From          string    `json:"from"`
	Until         string    `json:"until"`
}

func (Preferences) TableName() string { return "notification_preferences" }

func Defaults() Preferences {
	return Preferences{Verification: true, Results: true, Schedule: true, From: "22:00", Until: "08:00"}
}

func (p Preferences) Validate() error {
	_, a := time.Parse("15:04", p.From)
	_, b := time.Parse("15:04", p.Until)
	if a != nil || b != nil || len(p.From) != 5 || len(p.Until) != 5 || p.From == p.Until {
		return shared.Problem(422, "invalid_quiet_hours")
	}
	return nil
}

func (p Preferences) Enabled(kind string) bool {
	switch kind {
	case "PASSWORD_RESET", "PASSWORD_CHANGED":
		return true
	case "VERIFICATION_APPROVED", "VERIFICATION_REJECTED":
		return p.Verification
	case "APPLICATION_ACCEPTED", "APPLICATION_REJECTED", "APPLICATION_INVALIDATED", "JOINED", "INVITATION_JOINED", "WAITLIST_JOINED":
		return p.Results
	case "RECRUITMENT_CANCEL", "ACTIVITY_RESCHEDULED", "OCCURRENCE_CHANGED", "OCCURRENCE_CANCELLED", "OCCURRENCE_MOVED":
		return p.Schedule
	case "APPLICATION_PENDING", "APPLICATION_NUDGE":
		return p.Applications
	case "CHAT_UNREAD":
		return p.Chat
	case "INVITATION_PENDING":
		return p.Invitations
	case "WAITLIST_OFFER":
		return p.Offers
	case "FAVORITE_DEADLINE", "FAVORITE_LOW", "FAVORITE_OPEN":
		return p.Favorites
	case "SUBSCRIPTION_MATCH":
		return p.Subscriptions
	case "ACTIVITY_START":
		return p.Starts
	}
	return false
}

// Next returns the first permitted instant, including quiet periods crossing midnight.
func (p Preferences) Next(kind string, t time.Time) time.Time {
	if !p.Quiet || kind == "PASSWORD_RESET" || kind == "PASSWORD_CHANGED" {
		return t
	}
	local := t.In(shared.Shanghai())
	hm := local.Format("15:04")
	if p.From < p.Until && (hm < p.From || hm >= p.Until) || p.From > p.Until && hm < p.From && hm >= p.Until {
		return t
	}
	end, err := time.ParseInLocation("2006-01-02 15:04", local.Format("2006-01-02")+" "+p.Until, shared.Shanghai())
	if err != nil {
		return t
	}
	if !end.After(local) {
		end = end.AddDate(0, 0, 1)
	}
	return end.UTC()
}

type ReviewMailSetting struct {
	ID      int  `gorm:"primaryKey;autoIncrement:false" json:"-"`
	Enabled bool `gorm:"not null" json:"enabled"`
	Version int  `gorm:"not null" json:"version"`
	// Starting or cancelling a test changes Version but must not interrupt an SMTP retry.
	MailEpoch      int        `gorm:"not null;default:0" json:"-"`
	RecipientCount int        `gorm:"-" json:"recipient_count"`
	QQConfigured   bool       `gorm:"-" json:"qq_configured"`
	QQEnabled      bool       `gorm:"not null;default:false" json:"qq_enabled"`
	QQState        string     `gorm:"not null;default:''" json:"qq_state"`
	QQExpiresAt    *time.Time `json:"qq_expires_at,omitempty"`
	QQApp          string     `json:"-"`
	QQGroup        []byte     `json:"-"`
	QQProof        string     `json:"-"`
	QQNextAt       *time.Time `json:"-"`
	QQDelivery     string     `json:"qq_delivery,omitempty"`
}

// Keep only the allowlisted numeric rejection reason, never the response body.
type QQPermissionError int

func (QQPermissionError) Error() string { return ErrQQPermission.Error() }
func (QQPermissionError) Unwrap() error { return ErrQQPermission }

type QQBinding struct {
	Version   int       `json:"version"`
	Command   string    `json:"command"`
	ExpiresAt time.Time `json:"expires_at"`
}

var (
	ErrQQAccess         = shared.Problem(502, "qq_access_failed")
	ErrQQGateway        = shared.Problem(502, "qq_gateway_failed")
	ErrQQGatewayAddress = shared.Problem(502, "qq_gateway_address")
	ErrQQDial           = shared.Problem(502, "qq_dial_failed")
	ErrQQIntent         = shared.Problem(502, "qq_intent_denied")
	ErrQQPermission     = shared.Problem(422, "qq_group_permission")
	ErrQQQuiet          = shared.Problem(422, "qq_quiet_hours")
	ErrQQUncertain      = shared.Problem(502, "qq_unconfirmed")
)

type MailTask struct {
	ID            shared.ID `gorm:"primaryKey;autoIncrement:false"`
	UserID        shared.ID `gorm:"index"`
	Kind          string
	Reference     shared.ID
	RecruitmentID shared.ID
	Recipient     string // keyed digest of the binding at creation, never the email address
	EventKey      string `gorm:"uniqueIndex"`
	GroupKey      string
	Status        string    `gorm:"index:mail_ready,priority:1"`
	DueAt         time.Time `gorm:"index:mail_ready,priority:2"`
	Attempts      int
	Reason        string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}
