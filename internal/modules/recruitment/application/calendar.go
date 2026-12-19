package application

import (
	"context"
	"errors"
	"time"

	"csu-teamup/internal/modules/recruitment/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type CalendarTeam struct {
	ID             shared.ID `json:"id,string"`
	Title          string    `json:"title"`
	Location       string    `json:"location"`
	LocationType   string    `json:"location_type"`
	TimeNote       string    `json:"time_note,omitempty"`
	TimeType       string    `json:"time_type"`
	Owner          bool      `json:"owner"`
	Version        int       `json:"version"`
	ActivityStatus string    `json:"activity_status"`
}

type CalendarItem struct {
	domain.Occurrence
	MeetingNote   string       `json:"meeting_note,omitempty"`
	PreviousPlace string       `json:"previous_location,omitempty"`
	Reconfirm     bool         `json:"reconfirm,omitempty"`
	Team          CalendarTeam `json:"team"`
	Response      string       `json:"response"`
	Editable      bool         `json:"editable"`
}
type CalendarFeed struct {
	Today   string         `json:"today"`
	Items   []CalendarItem `json:"items"`
	Undated []CalendarTeam `json:"undated"`
}
type RosterMember struct {
	Reconfirm bool      `json:"reconfirm,omitempty"`
	UserID    shared.ID `json:"user_id,string"`
	Nickname  string    `json:"nickname"`
	Response  string    `json:"response"`
}
type OccurrenceView struct {
	CalendarItem
	Roster   []RosterMember `json:"roster,omitempty"`
	External int            `json:"external_count"`
}

func remainingSlots(db *gorm.DB, r domain.Recruitment, at time.Time) ([]PublicSession, error) {
	if !shared.OneOf(r.TimeType, "WEEKLY", "FIXED") {
		return nil, nil
	}
	slots := []PublicSession{}
	err := db.Model(&domain.Occurrence{}).Select("id,start_at,end_at,location_type,location").Where("recruitment_id=? AND status='SCHEDULED' AND end_at>?", r.ID, at).Order("start_at,id").Scan(&slots).Error
	return slots, err
}

func calendarTeam(r domain.Recruitment, user shared.ID) CalendarTeam {
	return CalendarTeam{ID: r.ID, Title: r.Title, Location: r.Location, LocationType: r.LocationType, TimeNote: r.TimeNote, TimeType: r.TimeType, Owner: r.OwnerID == user, Version: r.Version, ActivityStatus: r.ActivityStatus}
}

func calendarItem(r domain.Recruitment, o domain.Occurrence, user shared.ID, response string, t time.Time) CalendarItem {
	reconfirm := response == "RECONFIRM"
	if response == "" || reconfirm {
		response = "PENDING"
	}
	if r.ActivityStatus == "CANCELLED" {
		o.Status = "CANCELLED"
	}
	team := calendarTeam(r, user)
	team.Location, team.LocationType = o.Location, o.LocationType
	return CalendarItem{Occurrence: o, Team: team, Response: response, MeetingNote: o.MeetingNote, PreviousPlace: o.PreviousLocation, Reconfirm: reconfirm, Editable: r.ActivityStatus == "ACTIVE" && o.Status == "SCHEDULED" && o.StartAt.After(t)}
}

// A previous GOING is a request to reconfirm, never a current attendance.
const attendanceResponse = `CASE WHEN a.schedule_version=o.version THEN a.status WHEN a.status='GOING' THEN 'RECONFIRM' ELSE 'PENDING' END`

func (s *Service) Calendar(ctx context.Context, user, team shared.ID, day string) (CalendarFeed, error) {
	db := s.DB.WithContext(ctx)
	now := shared.Now()
	today := now.In(shared.Shanghai()).Format(time.DateOnly)
	out := CalendarFeed{Today: today, Items: []CalendarItem{}, Undated: []CalendarTeam{}}
	if day != "" {
		if _, err := time.ParseInLocation(time.DateOnly, day, shared.Shanghai()); err != nil {
			return out, shared.ErrInvalid
		}
	}
	q := db.Model(&domain.Recruitment{}).Joins("JOIN memberships m ON m.recruitment_id=recruitments.id AND m.left_at IS NULL AND m.user_id=?", user).
		Where("NOT recruitments.seeking AND moderation_status='NORMAL' AND activity_status IN ('ACTIVE','CANCELLED')")
	if team != 0 {
		q = q.Where("recruitments.id=?", team)
	}
	var teams []domain.Recruitment
	if err := q.Order("recruitments.id DESC").Find(&teams).Error; err != nil {
		return out, err
	}
	ids := make([]shared.ID, 0, len(teams))
	lookup := map[shared.ID]domain.Recruitment{}
	for _, r := range teams {
		if shared.OneOf(r.TimeType, "FLEXIBLE", "RECURRING") {
			if day == "" {
				out.Undated = append(out.Undated, calendarTeam(r, user))
			}
			continue
		}
		ids = append(ids, r.ID)
		lookup[r.ID] = r
	}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		domain.Occurrence
		Response string
	}
	onlyDay := day != ""
	if day == "" {
		day = today
	}
	start, _ := time.ParseInLocation(time.DateOnly, day, shared.Shanghai())
	q = db.Table("occurrences o").Select("o.*, "+attendanceResponse+" AS response").
		Joins("JOIN memberships m ON m.recruitment_id=o.recruitment_id AND m.user_id=? AND m.left_at IS NULL", user).
		Joins("LEFT JOIN attendances a ON a.membership_id=m.id AND a.occurrence_id=o.id").
		Where("o.recruitment_id IN ? AND o.end_at>? AND o.end_at>m.joined_at AND o.status<>'SUPERSEDED'", ids, start)
	if onlyDay {
		q = q.Where("o.start_at<?", start.AddDate(0, 0, 1))
	}
	if err := q.Order("o.start_at,o.id").Scan(&rows).Error; err != nil {
		return out, err
	}
	for _, o := range rows {
		out.Items = append(out.Items, calendarItem(lookup[o.RecruitmentID], o.Occurrence, user, o.Response, now))
	}
	return out, nil
}

func memberOccurrence(tx *gorm.DB, user, id shared.ID) (domain.Occurrence, domain.Recruitment, domain.Membership, error) {
	var o domain.Occurrence
	var r domain.Recruitment
	var m domain.Membership
	if err := tx.Take(&o, "id=? AND status<>'SUPERSEDED'", id).Error; err != nil {
		return o, r, m, storage.Missing(err)
	}
	if err := tx.Take(&r, "id=? AND moderation_status='NORMAL' AND activity_status IN ('ACTIVE','CANCELLED')", o.RecruitmentID).Error; err != nil {
		return o, r, m, storage.Missing(err)
	}
	err := tx.Take(&m, "user_id=? AND recruitment_id=? AND left_at IS NULL AND joined_at<?", user, r.ID, o.EndAt).Error
	return o, r, m, storage.Missing(err)
}

func (s *Service) Occurrence(ctx context.Context, user, id shared.ID) (OccurrenceView, error) {
	var result OccurrenceView
	db := s.DB.WithContext(ctx)
	o, r, m, err := memberOccurrence(db, user, id)
	if err != nil {
		return result, err
	}
	var response string
	if err := db.Table("occurrences o").Select(attendanceResponse+" AS response").Joins("LEFT JOIN attendances a ON a.occurrence_id=o.id AND a.membership_id=?", m.ID).Where("o.id=?", id).Scan(&response).Error; err != nil {
		return result, err
	}
	result.CalendarItem = calendarItem(r, o, user, response, shared.Now())
	if r.OwnerID == user {
		result.External = r.ExternalCount
		err = db.Table("memberships m").Select("m.user_id,u.nickname,"+attendanceResponse+" AS response").
			Joins("JOIN users u ON u.id=m.user_id").
			Joins("JOIN occurrences o ON o.id=?", id).
			Joins("LEFT JOIN attendances a ON a.occurrence_id=o.id AND a.membership_id=m.id").
			Where("m.recruitment_id=? AND m.left_at IS NULL AND m.joined_at<?", r.ID, o.EndAt).
			Order("m.joined_at,m.id").Scan(&result.Roster).Error
		for i := range result.Roster {
			if result.Roster[i].Response == "RECONFIRM" {
				result.Roster[i].Reconfirm = true
				result.Roster[i].Response = "PENDING"
			}
		}
	}
	return result, err
}

type AttendanceInput struct {
	Version  int    `json:"version"`
	Response string `json:"response"`
}

func lockOccurrence(tx *gorm.DB, id shared.ID) (domain.Recruitment, error) {
	var o domain.Occurrence
	var r domain.Recruitment
	if err := tx.Select("recruitment_id").Take(&o, "id=?", id).Error; err != nil {
		return r, storage.Missing(err)
	}
	err := storage.Lock(tx, &r, o.RecruitmentID)
	return r, err
}

func (c Commands) Attendance(user, id shared.ID, in AttendanceInput) error {
	tx := c.tx
	if _, err := lockOccurrence(tx, id); err != nil {
		return err
	}
	o, r, m, err := memberOccurrence(tx, user, id)
	if err != nil {
		return err
	}
	if in.Version != o.Version {
		return shared.ErrVersion
	}
	if !calendarItem(r, o, user, "", shared.Now()).Editable {
		return shared.Problem(409, "activity_started")
	}
	if !shared.OneOf(in.Response, "GOING", "LEAVE", "PENDING") {
		return shared.ErrInvalid
	}
	var old domain.Attendance
	err = tx.Take(&old, "membership_id=? AND occurrence_id=?", m.ID, id).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	next := domain.Attendance{MembershipID: m.ID, OccurrenceID: id, ScheduleVersion: o.Version, Status: in.Response}
	if old.ScheduleVersion == o.Version {
		next.ResumedAt = old.ResumedAt
		if old.Status == "LEAVE" && in.Response != "LEAVE" {
			now := shared.Now()
			next.ResumedAt = &now
		}
	}
	if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&next).Error; err != nil {
		return err
	}
	if in.Response == "LEAVE" {
		return skipCalendarMail(tx.Where("user_id=? AND reference=? AND kind='ACTIVITY_START'", user, id))
	}
	return nil
}
