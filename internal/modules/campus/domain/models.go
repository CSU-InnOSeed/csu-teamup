package domain

import (
	"time"

	"csu-teamup/internal/shared"
)

type City struct {
	ID      shared.ID `json:"id,string" gorm:"primaryKey;autoIncrement:false"`
	Name    string    `json:"name" gorm:"uniqueIndex"`
	Enabled bool      `json:"enabled"`
}

type School struct {
	ID      shared.ID `json:"id,string" gorm:"primaryKey;autoIncrement:false"`
	Name    string    `json:"name" gorm:"uniqueIndex"`
	Enabled bool      `json:"enabled"`
}

type Campus struct {
	ID       shared.ID `json:"id,string" gorm:"primaryKey;autoIncrement:false"`
	SchoolID shared.ID `json:"school_id,string" gorm:"uniqueIndex:campus_name"`
	CityID   shared.ID `json:"city_id,string" gorm:"index"`
	Name     string    `json:"name" gorm:"uniqueIndex:campus_name"`
	Enabled  bool      `json:"enabled"`
}

type Category struct {
	Code          string `json:"code" gorm:"primaryKey"`
	Name          string `json:"name"`
	Enabled       bool   `json:"enabled"`
	SchemaVersion int    `json:"schema_version"`
}

type SchoolSuggestion struct {
	ID         shared.ID `json:"id,string" gorm:"primaryKey;autoIncrement:false"`
	UserID     shared.ID `json:"user_id,string"`
	School     string    `json:"school"`
	Campus     string    `json:"campus"`
	City       string    `json:"city"`
	Status     string    `json:"status"`
	Resolution string    `json:"resolution"`
	CreatedAt  time.Time `json:"created_at"`
}

type Identity struct {
	UserID           shared.ID  `json:"user_id,string" gorm:"primaryKey;autoIncrement:false"`
	SchoolID         shared.ID  `json:"school_id,string" gorm:"uniqueIndex:school_student"`
	CampusID         shared.ID  `json:"campus_id,string"`
	CityID           shared.ID  `json:"city_id,string"`
	StudentDigest    string     `json:"-" gorm:"uniqueIndex:school_student"`
	ValidUntil       time.Time  `json:"valid_until"`
	RevokedAt        *time.Time `json:"revoked_at,omitempty"`
	ExpiryNotifiedAt *time.Time `json:"-"`
	VerificationID   shared.ID  `json:"verification_id,string"`
}

type Verification struct {
	ID             shared.ID  `json:"id,string" gorm:"primaryKey;autoIncrement:false"`
	UserID         shared.ID  `json:"user_id,string" gorm:"index"`
	SchoolID       shared.ID  `json:"school_id,string"`
	CampusID       shared.ID  `json:"campus_id,string"`
	ReviewBy       time.Time  `json:"review_by"`
	ValidityMonths int        `json:"-"`
	Names          []byte     `json:"-"`
	StudentDigest  string     `json:"-"`
	Status         string     `json:"status" gorm:"index"`
	Version        int        `json:"version"`
	ConsentVersion string     `json:"consent_version"`
	Reason         string     `json:"reason"`
	CreatedAt      time.Time  `json:"created_at"`
	DecidedAt      *time.Time `json:"decided_at,omitempty"`
	ReviewerID     *shared.ID `json:"reviewer_id,string,omitempty"`
	CardExpiresAt  *time.Time `json:"card_expires_at,omitempty"`
}

func (i Identity) Valid(at time.Time) bool {
	return i.UserID != 0 && i.RevokedAt == nil && at.Before(i.ValidUntil)
}

func (Campus) TableName() string { return "campuses" }
