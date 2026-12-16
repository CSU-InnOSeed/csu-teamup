package domain

import (
	"csu-teamup/internal/shared"
	"time"
)

type Slot struct {
	StartAt time.Time `json:"start_at" gorm:"index"`
	EndAt   time.Time `json:"end_at"`
}

func (s Slot) Overlaps(other Slot) bool {
	return s.StartAt.Before(other.EndAt) && other.StartAt.Before(s.EndAt)
}
func (s Slot) SameDay() bool {
	tz := shared.Shanghai()
	return s.StartAt.In(tz).Format(time.DateOnly) == s.EndAt.In(tz).Format(time.DateOnly)
}
func (s Slot) Week(n int) Slot {
	tz := shared.Shanghai()
	return Slot{StartAt: s.StartAt.In(tz).AddDate(0, 0, 7*n).UTC(), EndAt: s.EndAt.In(tz).AddDate(0, 0, 7*n).UTC()}
}

func (f RecruitmentFields) Schedule() ([]Slot, error) {
	if f.TimeType != "WEEKLY" && f.TimeType != "FIXED" {
		return nil, nil
	}
	if f.StartAt == nil || f.EndAt == nil || !f.EndAt.After(*f.StartAt) {
		return nil, shared.Problem(422, "invalid_end_at")
	}
	first := Slot{StartAt: *f.StartAt, EndAt: *f.EndAt}
	if f.TimeType == "FIXED" {
		return []Slot{first}, nil
	}
	tz := shared.Shanghai()
	start := first.StartAt.In(tz)
	until, err := time.ParseInLocation(time.DateOnly, f.RepeatUntil, tz)
	if err != nil || !start.Before(until.AddDate(0, 0, 1)) {
		return nil, shared.Problem(422, "invalid_repeat_until")
	}
	if !first.SameDay() {
		return nil, shared.Problem(422, "weekly_same_day")
	}
	if f.Weekday != (int(start.Weekday())+6)%7+1 {
		return nil, shared.Problem(422, "weekly_day_mismatch")
	}
	var slots []Slot
	for i := 0; start.AddDate(0, 0, i*7).Before(until.AddDate(0, 0, 1)); i++ {
		if i >= 26 {
			return nil, shared.Problem(422, "weekly_limit")
		}
		slots = append(slots, first.Week(i))
	}
	return slots, nil
}

type Occurrence struct {
	ID            shared.ID `json:"id,string" gorm:"primaryKey;autoIncrement:false"`
	RecruitmentID shared.ID `json:"recruitment_id,string" gorm:"index:calendar_team"`
	Ordinal       int       `json:"ordinal" gorm:"index:calendar_team"`
	Slot
	Location         string    `json:"location" gorm:"not null;default:''"`
	LocationType     string    `json:"location_type" gorm:"not null;default:''"`
	MeetingNote      string    `json:"-" gorm:"not null;default:''"`
	PreviousLocation string    `json:"-" gorm:"not null;default:''"`
	ChangedCount     int       `json:"-" gorm:"not null;default:0"`
	UnchangedCount   int       `json:"-" gorm:"not null;default:0"`
	Version          int       `json:"version"`
	Status           string    `json:"status"`
	UpdatedAt        time.Time `json:"-"`
}

type Attendance struct {
	MembershipID    shared.ID `gorm:"primaryKey;autoIncrement:false"`
	OccurrenceID    shared.ID `gorm:"primaryKey;autoIncrement:false;index"`
	ScheduleVersion int
	Status          string
	UpdatedAt       time.Time
	ResumedAt       *time.Time
}

type CalendarPreferences struct {
	UserID         shared.ID  `json:"-" gorm:"primaryKey;autoIncrement:false"`
	Day            bool       `json:"day"`
	Short          bool       `json:"short"`
	DayEnabledAt   *time.Time `json:"-"`
	ShortEnabledAt *time.Time `json:"-"`
	Version        int        `json:"version"`
}

type StartReminder struct {
	UserID          shared.ID `gorm:"primaryKey;autoIncrement:false"`
	OccurrenceID    shared.ID `gorm:"primaryKey;autoIncrement:false;index"`
	ScheduleVersion int       `gorm:"primaryKey;autoIncrement:false"`
	Hours           int       `gorm:"primaryKey;autoIncrement:false"`
	MembershipID    shared.ID
	DueAt           time.Time
	CreatedAt       time.Time
}
