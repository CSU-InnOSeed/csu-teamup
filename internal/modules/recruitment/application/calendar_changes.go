package application

import (
	"time"

	notify "csu-teamup/internal/modules/notification/domain"
	"csu-teamup/internal/modules/recruitment/domain"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

func skipCalendarMail(q *gorm.DB) error {
	return q.Model(&notify.MailTask{}).Where("kind IN ('OCCURRENCE_CHANGED','OCCURRENCE_CANCELLED','ACTIVITY_START','OCCURRENCE_MOVED') AND status IN ('QUEUED','RETRY')").Updates(map[string]any{"status": "SKIPPED", "reason": "schedule_changed"}).Error
}

func saveOccurrence(tx *gorm.DB, o *domain.Occurrence) error {
	if err := skipCalendarMail(tx.Where("reference=?", o.ID)); err != nil {
		return err
	}
	o.Version++
	if o.Status == "SCHEDULED" {
		if err := tx.Model(&domain.Attendance{}).Where("occurrence_id=? AND schedule_version=? AND status='LEAVE'", o.ID, o.Version-1).UpdateColumn("schedule_version", o.Version).Error; err != nil {
			return err
		}
	}
	return tx.Save(o).Error
}

// Retain the identifiers of future sessions. Changing only the repeat cutoff
// must not resurrect a cancelled week or discard a single-date adjustment.
func (s *Service) plan(tx *gorm.DB, r domain.Recruitment, previous *domain.RecruitmentFields) error {
	slots, err := r.Schedule()
	if err != nil {
		return err
	}
	var rows []domain.Occurrence
	if previous != nil {
		if err := tx.Where("recruitment_id=? AND status<>'SUPERSEDED'", r.ID).Order("ordinal").Find(&rows).Error; err != nil {
			return err
		}
	}
	now := shared.Now()
	untilOnly := previous != nil && previous.TimeType == "WEEKLY" && r.TimeType == "WEEKLY" && sameTime(previous.StartAt, r.StartAt) && sameTime(previous.EndAt, r.EndAt)
	if untilOnly {
		base, err := previous.Schedule()
		if err != nil {
			return err
		}
		// Past sessions from earlier rules can precede the first week of this one.
		offset := max(len(rows)-len(base), 0)
		rows = rows[offset:]
	}
	next := 0
	if len(rows) > 0 {
		next = rows[0].Ordinal - 1
	}
	if !untilOnly {
		for len(rows) > 0 && !rows[0].StartAt.After(now) {
			o := rows[0]
			// An ongoing fixed event is read-only. Rebuilding it would either rewrite
			// attendance after the start or create a second copy of the same event.
			if o.Status == "SCHEDULED" && now.Before(o.EndAt) {
				return shared.Problem(409, "activity_started")
			}
			next = max(next, o.Ordinal)
			rows = rows[1:]
		}
		if r.TimeType == "WEEKLY" {
			for len(slots) > 0 && !slots[0].StartAt.After(now) {
				slots = slots[1:]
			}
		}
	}
	var lastEnd time.Time
	for i, slot := range slots {
		if i >= len(rows) {
			if lastEnd.After(slot.StartAt) {
				return shared.Problem(422, "series_overlap")
			}
			next++
			o := domain.Occurrence{ID: s.ID(), RecruitmentID: r.ID, Ordinal: next, Slot: slot, Version: 1, Status: "SCHEDULED", Location: r.Location, LocationType: r.LocationType}
			if err := tx.Create(&o).Error; err != nil {
				return err
			}
			lastEnd = slot.EndAt
			continue
		}
		o := rows[i]
		next = max(next, o.Ordinal)
		if untilOnly {
			if o.Status == "SCHEDULED" {
				lastEnd = o.EndAt
			}
			continue
		}
		if o.Status == "SCHEDULED" && o.StartAt.Equal(slot.StartAt) && o.EndAt.Equal(slot.EndAt) {
			continue
		}
		o.Slot = slot
		o.PreviousLocation = ""
		o.Status = "SCHEDULED"
		if err := saveOccurrence(tx, &o); err != nil {
			return err
		}
	}
	for i := len(slots); i < len(rows); i++ {
		o := rows[i]
		if !o.StartAt.After(now) {
			continue
		}
		o.Status = "SUPERSEDED"
		if err := saveOccurrence(tx, &o); err != nil {
			return err
		}
	}
	return nil
}

func endSchedule(tx *gorm.DB, r domain.Recruitment) error {
	if err := skipCalendarMail(tx.Where("recruitment_id=?", r.ID)); err != nil {
		return err
	}
	return tx.Model(&domain.Occurrence{}).Where("recruitment_id=? AND status='SCHEDULED' AND end_at>?", r.ID, shared.Now()).
		Updates(map[string]any{"status": "CANCELLED", "version": gorm.Expr("version+1")}).Error
}

type ChangeInput struct {
	Scope       string `json:"scope"`
	Version     int    `json:"version"`
	TeamVersion int    `json:"team_version"`
	Confirm     bool   `json:"confirm"`
	domain.Slot
}

func (c Commands) ChangeOccurrence(user, id shared.ID, cancel bool, in ChangeInput) error {
	tx, s := c.tx, c.service
	r, err := lockOccurrence(tx, id)
	if err != nil {
		return err
	}
	if r.OwnerID != user || r.ModerationStatus != "NORMAL" {
		return shared.ErrMissing
	}
	if _, err := s.Campus.RequireCampus(tx, user); err != nil {
		return err
	}
	if r.ActivityStatus != "ACTIVE" {
		return shared.ErrState
	}
	if r.Version != in.TeamVersion {
		return shared.ErrVersion
	}
	if !in.Confirm || !shared.OneOf(in.Scope, "ONE", "FUTURE") || in.Scope == "FUTURE" && r.TimeType != "WEEKLY" {
		return shared.Problem(409, "confirmation_required")
	}
	var rows []domain.Occurrence
	if err := tx.Where("recruitment_id=? AND status='SCHEDULED'", r.ID).Order("ordinal").Find(&rows).Error; err != nil {
		return err
	}
	selected := -1
	for i, o := range rows {
		if o.ID == id {
			selected = i
			break
		}
	}
	if selected < 0 {
		return shared.ErrState
	}
	target := rows[selected]
	if target.Version != in.Version {
		return shared.ErrVersion
	}
	now := shared.Now()
	if !now.Before(target.StartAt) {
		return shared.Problem(409, "activity_started")
	}
	if !cancel {
		if !in.StartAt.After(now) || !in.EndAt.After(in.StartAt) {
			return shared.Problem(422, "invalid_end_at")
		}
		if r.TimeType == "WEEKLY" && !in.SameDay() {
			return shared.Problem(422, "weekly_same_day")
		}
		if r.TimeType == "FIXED" && r.Deadline.After(in.EndAt) {
			return shared.Problem(422, "invalid_deadline")
		}
	} else if r.TimeType == "FIXED" {
		_, err := c.StateRecruitment(user, r.ID, "cancel", r.Version, "队长取消本次活动")
		return err
	}
	impact, err := s.occurrenceImpact(tx, r)
	if err != nil {
		return err
	}
	series := in.Scope == "FUTURE"
	changed := []int{}
	for i := selected; i < len(rows); i++ {
		if !series && i != selected {
			break
		}
		o := &rows[i]
		if !now.Before(o.StartAt) {
			return shared.ErrState
		}
		if cancel {
			o.Status = "CANCELLED"
		} else {
			slot := in.Slot.Week(o.Ordinal - target.Ordinal)
			if o.StartAt.Equal(slot.StartAt) && o.EndAt.Equal(slot.EndAt) {
				continue
			}
			o.Slot = slot
			o.PreviousLocation = ""
		}
		changed = append(changed, i)
	}
	if len(changed) == 0 {
		return nil
	}
	var previous *domain.Occurrence
	for i := range rows {
		if rows[i].Status != "SCHEDULED" {
			continue
		}
		if previous != nil && previous.EndAt.After(rows[i].StartAt) {
			return shared.Problem(422, "series_overlap")
		}
		previous = &rows[i]
	}
	// A team with no remaining session cannot offer seats. Keep all cancelled
	// dates visible to its members and leave the activity history intact.
	noSessions := previous == nil || !previous.EndAt.After(now)
	if noSessions {
		r.RecruitStatus = "CLOSED"
	} else if r.Deadline.After(previous.EndAt) {
		r.Deadline = previous.EndAt
	}
	for _, index := range changed {
		if err := saveOccurrence(tx, &rows[index]); err != nil {
			return err
		}
	}
	// Preserve the series rule for individual exceptions.
	if r.TimeType == "FIXED" {
		r.StartAt, r.EndAt = &in.StartAt, &in.EndAt
	}
	if series && target.Ordinal == 1 && !cancel {
		r.StartAt, r.EndAt = &in.StartAt, &in.EndAt
		r.Weekday = (int(in.StartAt.In(shared.Shanghai()).Weekday())+6)%7 + 1
		r.RepeatUntil = rows[len(rows)-1].StartAt.In(shared.Shanghai()).Format(time.DateOnly)
	}
	r.Version++
	if err := tx.Save(&r).Error; err != nil {
		return err
	}
	if noSessions {
		if err := s.invalidateApplications(tx, r.ID, "recruitment_changed", nil); err != nil {
			return err
		}
		if err := s.syncQueue(tx, r, "terms"); err != nil {
			return err
		}
	} else if err := s.reconfirmAdmissions(tx, r, impact, "时间"); err != nil {
		return err
	}
	kind := "OCCURRENCE_CHANGED"
	if cancel {
		kind = "OCCURRENCE_CANCELLED"
	}
	// One change notice per recipient even when all subsequent weeks move.
	return s.notifyMembers(tx, r, kind, rows[changed[0]].ID)
}
