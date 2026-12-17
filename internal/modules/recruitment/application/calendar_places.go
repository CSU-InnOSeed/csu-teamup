package application

import (
	"encoding/json"
	"strings"
	"time"

	"csu-teamup/internal/modules/recruitment/domain"
	"csu-teamup/internal/shared"
)

type PlaceInput struct {
	Version      int     `json:"version"`
	TeamVersion  int     `json:"team_version"`
	Scope        string  `json:"scope"`
	Location     string  `json:"location"`
	LocationType string  `json:"location_type"`
	MeetingNote  *string `json:"meeting_note,omitempty"`
	NoteOnly     bool    `json:"note_only,omitempty"`
	PreviewToken string  `json:"preview_token,omitempty"`
}

type PlaceChange struct {
	PublicSession
	Reconfirm int  `json:"reconfirm"`
	Leave     int  `json:"leave"`
	Moved     bool `json:"moved"`
}
type PlacePreview struct {
	Changes      []PlaceChange `json:"changes"`
	Token        string        `json:"token"`
	Members      int           `json:"members"`
	Reconfirm    int           `json:"reconfirm"`
	Applications int           `json:"applications"`
	Invitations  int           `json:"invitations"`
	Waiters      int           `json:"waiters"`
}

func (c Commands) ChangePlace(user, id shared.ID, in PlaceInput, preview bool) (PlacePreview, error) {
	tx, s := c.tx, c.service
	var result PlacePreview
	r, err := lockOccurrence(tx, id)
	if err != nil {
		return result, err
	}
	if r.OwnerID != user || r.ModerationStatus != "NORMAL" {
		return result, shared.ErrMissing
	}
	if _, err = s.Campus.RequireCampus(tx, user); err != nil {
		return result, err
	}
	if r.ActivityStatus != "ACTIVE" {
		return result, shared.ErrState
	}
	if r.Version != in.TeamVersion {
		return result, shared.ErrVersion
	}
	in.Location = strings.TrimSpace(in.Location)
	if in.LocationType == "ONLINE" && in.Location == "" {
		in.Location = "线上"
	}
	if !shared.OneOf(in.Scope, "ONE", "FUTURE") || in.Scope == "FUTURE" && r.TimeType != "WEEKLY" ||
		in.NoteOnly && in.MeetingNote == nil ||
		!in.NoteOnly && (!shared.OneOf(in.LocationType, "ONLINE", "OFFLINE") || !shared.ValidLength(in.Location, 2, 100) || domain.ContainsContact(in.Location)) {
		return result, shared.ErrInvalid
	}
	if in.MeetingNote != nil {
		*in.MeetingNote = strings.TrimSpace(*in.MeetingNote)
		if !shared.ValidLength(*in.MeetingNote, 0, 200) {
			return result, shared.ErrInvalid
		}
	}
	var rows []domain.Occurrence
	if err = tx.Where("recruitment_id=? AND status='SCHEDULED' AND start_at>?", r.ID, shared.Now()).Order("start_at,id").Find(&rows).Error; err != nil {
		return result, err
	}
	first := -1
	for i, o := range rows {
		if o.ID == id {
			first = i
			break
		}
	}
	if first < 0 {
		return result, shared.Problem(409, "activity_started")
	}
	if rows[first].Version != in.Version {
		return result, shared.ErrVersion
	}
	affected := rows[first:]
	if in.Scope == "ONE" {
		affected = affected[:1]
	}
	type answer struct {
		MembershipID, OccurrenceID shared.ID
		Status                     string
		ScheduleVersion            int
		UpdatedAt                  time.Time
	}
	var answers []answer
	if err = tx.Table("attendances a").Select("a.*").Joins("JOIN memberships m ON m.id=a.membership_id AND m.left_at IS NULL").
		Joins("JOIN occurrences o ON o.id=a.occurrence_id AND o.recruitment_id=m.recruitment_id").
		Where("m.recruitment_id=? AND o.status='SCHEDULED' AND o.start_at>=?", r.ID, rows[first].StartAt).
		Order("a.occurrence_id,a.membership_id").Scan(&answers).Error; err != nil {
		return result, err
	}
	unique := map[shared.ID]bool{}
	var updates []domain.Occurrence
	moved := 0
	for _, o := range affected {
		diff := !in.NoteOnly && (o.Location != in.Location || o.LocationType != in.LocationType)
		if !diff && (in.MeetingNote == nil || *in.MeetingNote == o.MeetingNote) {
			continue
		}
		item := PlaceChange{PublicSession: PublicSession{ID: o.ID, StartAt: o.StartAt, EndAt: o.EndAt, Location: o.Location, LocationType: o.LocationType}, Moved: diff}
		for _, a := range answers {
			if a.OccurrenceID != o.ID || a.ScheduleVersion != o.Version {
				continue
			}
			if a.Status == "LEAVE" {
				item.Leave++
			}
			if diff && a.Status == "GOING" {
				unique[a.MembershipID] = true
				item.Reconfirm++
			}
		}
		if diff {
			moved++
		}
		result.Changes = append(result.Changes, item)
		updates = append(updates, o)
	}
	if len(updates) == 0 {
		return result, shared.Problem(422, "location_unchanged")
	}
	impact, err := s.occurrenceImpact(tx, r)
	if err != nil {
		return result, err
	}
	result.Members = impact.Members
	result.Reconfirm = len(unique)
	if moved > 0 {
		result.Applications = impact.Applications
		result.Invitations = impact.Invitations
		result.Waiters = impact.Waiters
	}
	// The same names and totals can hide a different roster. Bind the preview
	// to the actual records and their replies while the team is locked.
	token := in.PreviewToken
	in.PreviewToken = ""
	raw, err := json.Marshal([]any{user, id, in, impact.Token, result, answers})
	if err != nil {
		return result, err
	}
	result.Token = s.Cipher.Digest(string(raw))
	if preview {
		return result, nil
	}
	if token != result.Token {
		return result, shared.Problem(409, "place_preview_stale")
	}
	ref := updates[0].ID
	for i, o := range updates {
		if in.MeetingNote != nil {
			o.MeetingNote = *in.MeetingNote
		}
		if !result.Changes[i].Moved {
			// A note is member-only. Do not change the scheduling version or clock.
			if err = tx.Model(&o).UpdateColumn("meeting_note", o.MeetingNote).Error; err != nil {
				return result, err
			}
			continue
		}
		o.PreviousLocation = o.Location
		o.ChangedCount = moved
		o.UnchangedCount = len(rows) - moved
		o.Location, o.LocationType = in.Location, in.LocationType
		if err = saveOccurrence(tx, &o); err != nil {
			return result, err
		}
	}
	if moved > 0 {
		for _, v := range result.Changes {
			if v.Moved {
				ref = v.ID
				break
			}
		}
		if r.TimeType == "FIXED" || in.Scope == "FUTURE" {
			r.Location, r.LocationType = in.Location, in.LocationType
		}
	}
	r.Version++
	if err = tx.Save(&r).Error; err != nil {
		return result, err
	}
	kind := "OCCURRENCE_NOTE"
	if moved > 0 {
		if err = s.reconfirmAdmissions(tx, r, impact, "地点"); err != nil {
			return result, err
		}
		kind = "OCCURRENCE_MOVED"
	}
	return result, s.notifyMembers(tx, r, kind, ref)
}
