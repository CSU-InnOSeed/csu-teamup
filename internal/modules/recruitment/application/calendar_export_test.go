package application

import (
	"csu-teamup/internal/modules/recruitment/domain"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestICalendarEscapingAndTimezone(t *testing.T) {
	r := domain.Recruitment{RecruitmentFields: domain.RecruitmentFields{Title: strings.Repeat("每周", 20) + ";a,b\\c\r\nBEGIN:VALARM", Location: "图书馆", Description: "PRIVATE NOTE"}}
	start := time.Date(2027, 1, 3, 16, 30, 0, 0, time.UTC)
	o := domain.Occurrence{ID: 987, Slot: domain.Slot{StartAt: start, EndAt: start.Add(time.Hour)}, Version: 3}
	data := string(calendarFile("https://example.org/", r, []domain.Occurrence{o}, start))
	for _, line := range strings.Split(data, "\r\n") {
		if len(line) > 75 || !utf8.ValidString(line) || strings.ContainsAny(line, "\r\n") {
			t.Fatalf("malformed: %q", line)
		}
	}
	data = strings.ReplaceAll(data, "\r\n ", "")
	for _, want := range []string{"UID:987@luban.teamup", "SEQUENCE:3", "DTSTART;TZID=Asia/Shanghai:20270104T003000", "DTEND;TZID=Asia/Shanghai:20270104T013000", `\;a\,b\\c\nBEGIN:VALARM`, "URL:https://example.org/me/calendar?focus=987"} {
		if !strings.Contains(data, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(data, "\r\nBEGIN:VALARM") || strings.Contains(data, "PRIVATE") {
		t.Fatal("calendar injection or disclosure")
	}
}
