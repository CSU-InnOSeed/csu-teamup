package domain

import (
	"csu-teamup/internal/shared"
	"time"
)

type WaitEntry struct {
	ProposedID    string     `json:"proposed_id,omitempty" gorm:"not null;default:''"`
	RoleID        string     `json:"role_id,omitempty" gorm:"not null;default:''"`
	ID            shared.ID  `gorm:"primaryKey;autoIncrement:false" json:"id,string"`
	UserID        shared.ID  `gorm:"index" json:"user_id,string"`
	RecruitmentID shared.ID  `gorm:"index" json:"recruitment_id,string"`
	Status        string     `json:"status"`
	Role          string     `json:"role"`
	Skills        []string   `gorm:"serializer:json;type:jsonb" json:"skills"`
	ActionID      shared.ID  `json:"action_id,string,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	OfferedAt     *time.Time `json:"offered_at,omitempty"`
	ExpiresAt     *time.Time `gorm:"index" json:"expires_at,omitempty"`
	DecidedAt     *time.Time `json:"decided_at,omitempty"`
	Version       int        `json:"version"`
}

type WaitPrompt struct {
	RecruitmentID shared.ID `gorm:"primaryKey;autoIncrement:false"`
	ID            shared.ID `gorm:"uniqueIndex;autoIncrement:false"`
	OwnerID       shared.ID `gorm:"index"`
	Available     int
	CreatedAt     time.Time
}

func (r Recruitment) Remaining() int {
	return max(0, r.Capacity-r.MemberCount-r.ExternalCount-r.Reserved)
}

func (r Recruitment) ConfirmUntil(now time.Time) time.Time {
	end := now.Add(30 * time.Minute)
	if r.Deadline.Before(end) {
		return r.Deadline
	}
	return end
}

func (w WaitEntry) Open() bool { return shared.OneOf(w.Status, "WAITING", "OFFERED", "RECONFIRM") }

func (w WaitEntry) OfferedRole() string {
	if w.ProposedID != "" {
		return w.ProposedID
	}
	return w.RoleID
}

func (w WaitEntry) CanAccept(action shared.ID, t time.Time) bool {
	return w.Status == "OFFERED" && action != 0 && action == w.ActionID && w.ExpiresAt != nil && t.Before(*w.ExpiresAt)
}
