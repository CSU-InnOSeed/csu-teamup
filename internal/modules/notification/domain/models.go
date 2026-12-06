package domain

import (
	"time"

	"csu-teamup/internal/shared"
)

type Notification struct {
	ID            shared.ID  `json:"id,string" gorm:"primaryKey;autoIncrement:false"`
	UserID        shared.ID  `json:"-" gorm:"index"`
	Type          string     `json:"type"`
	Reference     shared.ID  `json:"reference_id,string"`
	RecruitmentID shared.ID  `json:"recruitment_id,string,omitempty"`
	ReadAt        *time.Time `json:"read_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}
