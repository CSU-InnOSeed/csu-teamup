package domain

import (
	"io"
	"time"

	"csu-teamup/internal/shared"
)

type Asset struct {
	Ready             bool       `json:"-"`
	ID                shared.ID  `json:"id,string" gorm:"primaryKey;autoIncrement:false"`
	OwnerID           shared.ID  `json:"-" gorm:"index"`
	Purpose           string     `json:"purpose"`
	MIME              string     `json:"mime"`
	Size              int64      `json:"size"`
	ParentID          shared.ID  `json:"-" gorm:"index"`
	DeleteAfter       *time.Time `json:"-" gorm:"index"`
	NextDeleteAttempt *time.Time `json:"-"`
	DeleteFailures    int        `json:"-"`
	CreatedAt         time.Time  `json:"created_at"`
}

type File struct {
	Body io.ReadCloser
	MIME string
}

const (
	AssetVerification = "VERIFICATION"
	AssetRecruitment  = "RECRUITMENT"
	AssetContact      = "CONTACT"
	AssetReport       = "REPORT"
	AssetFeedback     = "FEEDBACK"
	AssetAvatar       = "AVATAR"
)

func (a Asset) CanBindTo(parent shared.ID, at time.Time) bool {
	return (a.ParentID == 0 || a.ParentID == parent) && (a.DeleteAfter == nil || at.Before(*a.DeleteAfter))
}
