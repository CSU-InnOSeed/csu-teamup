package domain

import (
	"time"

	"csu-teamup/internal/shared"
)

type Feedback struct {
	ID         shared.ID  `json:"id,string" gorm:"primaryKey;autoIncrement:false"`
	UserID     shared.ID  `json:"user_id,string" gorm:"index;not null"`
	Message    string     `json:"message"`
	ImageCount int        `json:"image_count"`
	Status     string     `json:"status" gorm:"index;not null"`
	Resolution string     `json:"resolution,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	DecidedAt  *time.Time `json:"decided_at,omitempty"`
}

func (Feedback) TableName() string { return "feedback" }

type Report struct {
	ID          shared.ID  `json:"id,string" gorm:"primaryKey;autoIncrement:false"`
	UserID      shared.ID  `json:"-" gorm:"index"`
	ObjectType  string     `json:"object_type"`
	ObjectID    shared.ID  `json:"object_id,string"`
	ContextID   shared.ID  `json:"context_id,string,omitempty"`
	Reason      string     `json:"reason"`
	Description string     `json:"description"`
	Status      string     `json:"status"`
	Resolution  string     `json:"resolution,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	DecidedAt   *time.Time `json:"decided_at,omitempty"`
}

type Audit struct {
	ID        shared.ID `json:"id,string" gorm:"primaryKey;autoIncrement:false"`
	AdminID   shared.ID `json:"admin_id,string" gorm:"index"`
	Action    string    `json:"action"`
	ObjectID  shared.ID `json:"object_id,string"`
	Reason    string    `json:"reason,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type Event struct {
	Elapsed   *int      `gorm:"column:elapsed_seconds" json:"-"`
	ID        string    `json:"id" gorm:"primaryKey"`
	UserID    shared.ID `json:"-"`
	Type      string    `json:"type"`
	Reference shared.ID `json:"reference_id,string"`
	Channel   string    `json:"channel,omitempty"`
	CreatedAt time.Time `json:"created_at" gorm:"index"`
}

type Policy struct {
	ID                 int    `json:"-" gorm:"primaryKey;autoIncrement:false"`
	Version            int    `json:"version"`
	VerificationMonths int    `json:"verification_months"`
	ReviewTimeoutDays  int    `json:"review_timeout_days"`
	MaxCapacity        int    `json:"max_capacity"`
	ReviewHours        string `json:"review_hours"`
	AppealHelp         string `json:"appeal_help"`
}

type Appeal struct {
	ID         shared.ID  `json:"id,string" gorm:"primaryKey;autoIncrement:false"`
	UserID     shared.ID  `json:"user_id,string" gorm:"index"`
	Type       string     `json:"object_type"`
	ObjectID   shared.ID  `json:"object_id,string"`
	Message    string     `json:"message"`
	Status     string     `json:"status"`
	Resolution string     `json:"resolution,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	DecidedAt  *time.Time `json:"decided_at,omitempty"`
}
