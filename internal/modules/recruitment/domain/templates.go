package domain

import (
	"csu-teamup/internal/shared"
	"time"
)

type RecruitmentTemplate struct {
	ID        shared.ID `json:"id,string" gorm:"primaryKey;autoIncrement:false"`
	UserID    shared.ID `json:"-" gorm:"uniqueIndex:template_name"`
	Name      string    `json:"name" gorm:"uniqueIndex:template_name"`
	Payload   []byte    `json:"-"`
	Version   int       `json:"version"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Keep an explicit allowlist for historical copies and personal templates.
// This type cannot hold contact bindings, attachments, absolute dates or a roster.
type TemplateFields struct {
	RolePlan     []Role            `json:"role_plan,omitempty"`
	Weekday      int               `json:"weekday,omitempty"`
	Title        string            `json:"title"`
	Description  string            `json:"description"`
	Requirements string            `json:"requirements"`
	Category     string            `json:"category"`
	Extra        map[string]string `json:"extra"`
	Tags         []string          `json:"tags"`
	TimeType     string            `json:"time_type"`
	TimeNote     string            `json:"time_note"`
	LocationType string            `json:"location_type"`
	Location     string            `json:"location"`
	Capacity     int               `json:"capacity"`
	JoinMode     string            `json:"join_mode"`
	FeeType      string            `json:"fee_type"`
	FeeNote      string            `json:"fee_note"`
}

func Reusable(f RecruitmentFields, category, joinMode string) TemplateFields {
	extra := make(map[string]string)
	for _, k := range categoryFields[category] {
		if v, ok := f.Extra[k]; ok {
			extra[k] = v
		}
	}
	var plan []Role
	if category == "COMPETITION" {
		for _, role := range f.RolePlan {
			plan = append(plan, Role{Name: role.Name, Target: role.Target, Skills: role.Skills})
		}
	}
	return TemplateFields{RolePlan: plan, Weekday: f.Weekday, Title: f.Title, Description: f.Description, Requirements: f.Requirements, Category: category, Extra: extra,
		Tags: f.Tags, TimeType: f.TimeType, TimeNote: f.TimeNote, LocationType: f.LocationType, Location: f.Location, Capacity: f.Capacity, JoinMode: joinMode, FeeType: f.FeeType, FeeNote: f.FeeNote}
}
