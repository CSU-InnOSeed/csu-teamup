package domain

import (
	"csu-teamup/internal/shared"
	"strings"
	"time"
)

var categoryFields = map[string][]string{
	"COMPETITION": {"name", "role", "skills", "goal", "commitment"},
	"SPORT":       {"sport", "level", "equipment"},
	"GAME":        {"game", "platform", "level", "style", "voice"},
	"STUDY":       {"subject", "goal", "frequency"},
	"OTHER":       {"requirements", "interest", "experience", "equipment"},
}

func (f *RecruitmentFields) Validate(category string, published, previousDeadline, now time.Time, confirmed int) error {
	if f.LinkedCard && !f.Seeking {
		return shared.ErrInvalid
	}
	if f.Seeking && (category != "COMPETITION" || f.Capacity != 2 || f.ExternalCount != 0 || len(f.RolePlan) > 0 ||
		f.TimeType != "FLEXIBLE" || f.FeeType != "FREE" ||
		strings.TrimSpace(f.Extra["name"]) == "" || strings.TrimSpace(f.Extra["role"]) == "") {
		return shared.ErrInvalid
	}
	f.Title = strings.TrimSpace(f.Title)
	f.Description = strings.TrimSpace(f.Description)
	f.Location = strings.TrimSpace(f.Location)
	if !shared.ValidLength(f.Title, 4, 40) || !shared.ValidLength(f.Description, 10, 2000) || !shared.ValidLength(f.Requirements, 0, 500) ||
		!shared.OneOf(f.Visibility, "SCHOOL", "CITY", "PUBLIC") || !shared.OneOf(f.FeeType, "FREE", "AA", "OTHER") ||
		!shared.ValidLength(strings.TrimSpace(f.FeeNote), 0, 200) || (f.FeeType != "FREE" && strings.TrimSpace(f.FeeNote) == "") ||
		!shared.OneOf(f.LocationType, "ONLINE", "OFFLINE") || !shared.ValidLength(f.Location, 2, 100) ||
		f.ExternalCount < 0 || f.Capacity < 2 || f.Capacity > 100 || f.Capacity < confirmed+f.ExternalCount ||
		len(f.Tags) > 5 {
		return shared.ErrInvalid
	}
	for _, tag := range f.Tags {
		if !shared.ValidLength(strings.TrimSpace(tag), 1, 15) {
			return shared.ErrInvalid
		}
	}
	for key, value := range f.Extra {
		if !shared.OneOf(key, categoryFields[category]...) || !shared.ValidLength(value, 0, 200) {
			return shared.ErrInvalid
		}
	}
	if f.TimeType != "WEEKLY" {
		f.Weekday = 0
		f.RepeatUntil = ""
	}
	var lastEnd *time.Time
	switch f.TimeType {
	case "FIXED":
		if f.StartAt == nil || f.EndAt == nil || !f.EndAt.After(*f.StartAt) {
			return shared.ErrInvalid
		}
		lastEnd = f.EndAt
	case "WEEKLY":
		series, err := f.Schedule()
		if err != nil {
			return err
		}
		lastEnd = &series[len(series)-1].EndAt
		if previousDeadline.IsZero() && !f.StartAt.After(now) {
			return shared.Problem(422, "weekly_start_past")
		}
		f.TimeNote = ""
	case "RECURRING":
		if !shared.ValidLength(strings.TrimSpace(f.TimeNote), 1, 100) || f.EndAt != nil {
			return shared.ErrInvalid
		}
	case "FLEXIBLE":
		if !shared.ValidLength(strings.TrimSpace(f.TimeNote), 10, 100) || f.StartAt != nil || f.EndAt != nil {
			return shared.ErrInvalid
		}
	default:
		return shared.ErrInvalid
	}
	limit := published.AddDate(0, 0, 90)
	if lastEnd != nil {
		if !lastEnd.After(now) {
			return shared.Problem(422, "invalid_end_at")
		}
		if lastEnd.Before(limit) {
			limit = *lastEnd
		}
	}
	if f.Deadline.IsZero() {
		f.Deadline = limit
		if lastEnd == nil {
			f.Deadline = published.AddDate(0, 0, 7)
		}
	}
	if (!f.Deadline.Equal(previousDeadline) && !f.Deadline.After(now)) || f.Deadline.After(limit) {
		return shared.Problem(422, "invalid_deadline")
	}
	return nil
}

func (r Recruitment) StateAt(t time.Time) string {
	switch {
	case r.ModerationStatus == "HIDDEN":
		return "HIDDEN"
	case r.ActivityStatus != "ACTIVE":
		return r.ActivityStatus
	case r.RecruitStatus != "OPEN":
		return r.RecruitStatus
	case !t.Before(r.Deadline):
		return "EXPIRED"
	case r.Remaining() <= 0:
		return "FULL"
	default:
		return "OPEN"
	}
}

func (r *Recruitment) ChangeState(action, reason string, t time.Time) error {
	switch action {
	case "pause":
		if r.RecruitStatus != "OPEN" {
			return shared.ErrState
		}
		r.RecruitStatus = "PAUSED"
	case "resume":
		if r.RecruitStatus != "PAUSED" || !t.Before(r.Deadline) {
			return shared.ErrState
		}
		r.RecruitStatus = "OPEN"
	case "close", "end", "cancel":
		if action == "cancel" && !shared.ValidLength(strings.TrimSpace(reason), 1, 300) {
			return shared.ErrInvalid
		}
		r.RecruitStatus = "CLOSED"
		if action == "end" {
			r.ActivityStatus = "ENDED"
		}
		if action == "cancel" {
			r.ActivityStatus = "CANCELLED"
			r.ActivityReason = reason
		}
	default:
		return shared.ErrInvalid
	}
	r.Version++
	return nil
}
