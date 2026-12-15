package domain

import (
	"csu-teamup/internal/shared"
	"time"
)

// No participant identities or conversation foreign key. Deletion of the
// source conversation must not delete an open case's selected excerpts.
type ChatEvidence struct {
	ReportID  shared.ID `gorm:"primaryKey;autoIncrement:false"`
	MessageID shared.ID `gorm:"primaryKey;autoIncrement:false"`
	SentAt    time.Time
	Body      []byte `json:"-"`
}
type ChatReceipt struct {
	Digest   string    `gorm:"primaryKey"`
	ReportID shared.ID `gorm:"index"`
}
