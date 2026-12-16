package application

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"csu-teamup/internal/modules/recruitment/domain"
	"csu-teamup/internal/shared"
)

func (s *Service) ExportCalendar(ctx context.Context, user, id shared.ID, remaining bool) ([]byte, error) {
	db := s.DB.WithContext(ctx)
	o, r, _, err := memberOccurrence(db, user, id)
	if err != nil {
		return nil, err
	}
	if r.ActivityStatus != "ACTIVE" || o.Status != "SCHEDULED" {
		return nil, shared.ErrState
	}
	rows := []domain.Occurrence{o}
	now := shared.Now()
	if remaining {
		if r.TimeType != "WEEKLY" {
			return nil, shared.ErrInvalid
		}
		rows = nil
		if err := db.Where("recruitment_id=? AND status='SCHEDULED' AND end_at>?", r.ID, now).Order("start_at").Find(&rows).Error; err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			return nil, shared.ErrState
		}
	}
	return calendarFile(s.Website, r, rows, now), nil
}

// RFC 5545 TEXT escaping and folding by octets without splitting UTF-8 runes.
var escapeCalendarText = strings.NewReplacer("\\", "\\\\", "\r\n", "\\n", "\n", "\\n", "\r", "\\n", ";", "\\;", ",", "\\,")

func calendarFile(site string, r domain.Recruitment, rows []domain.Occurrence, now time.Time) []byte {
	var b strings.Builder
	line := func(text string) {
		size := 0
		for _, ch := range text {
			n := utf8.RuneLen(ch)
			if size+n > 75 {
				b.WriteString("\r\n ")
				size = 1
			}
			b.WriteRune(ch)
			size += n
		}
		b.WriteString("\r\n")
	}
	tz := shared.Shanghai()
	for _, l := range []string{
		"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//Luban//Teamup Calendar//ZH", "CALSCALE:GREGORIAN",
		"BEGIN:VTIMEZONE", "TZID:Asia/Shanghai", "BEGIN:STANDARD", "DTSTART:19920101T000000", "TZOFFSETFROM:+0800", "TZOFFSETTO:+0800", "TZNAME:CST", "END:STANDARD", "END:VTIMEZONE",
	} {
		line(l)
	}
	base, err := url.Parse(site)
	link := err == nil && base.Host != "" && base.User == nil && (base.Scheme == "https" || base.Scheme == "http")
	for _, o := range rows {
		line("BEGIN:VEVENT")
		line("UID:" + shared.Number(o.ID) + "@luban.teamup")
		line("SEQUENCE:" + strconv.Itoa(o.Version))
		line("DTSTAMP:" + now.UTC().Format("20060102T150405Z"))
		line("DTSTART;TZID=Asia/Shanghai:" + o.StartAt.In(tz).Format("20060102T150405"))
		line("DTEND;TZID=Asia/Shanghai:" + o.EndAt.In(tz).Format("20060102T150405"))
		line("SUMMARY:" + escapeCalendarText.Replace(r.Title))
		location := o.Location
		if o.LocationType == "" {
			location = r.Location
		}
		line("LOCATION:" + escapeCalendarText.Replace(location))
		if link {
			target := base.JoinPath("me", "calendar")
			target.RawQuery = "focus=" + shared.Number(o.ID)
			target.Fragment = ""
			line("URL:" + target.String())
		}
		line("END:VEVENT")
	}
	line("END:VCALENDAR")
	return []byte(b.String())
}
