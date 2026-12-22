package domain

import (
	"strings"
	"testing"
	"time"
)

func TestRecruitmentShortText(t *testing.T) {
	now := time.Now()
	base := RecruitmentFields{
		Title: "球", Description: "约", Location: "馆", TimeNote: "晚",
		TimeType: "FLEXIBLE", LocationType: "OFFLINE", Visibility: "PUBLIC", FeeType: "FREE", Capacity: 2,
	}
	validate := func(f RecruitmentFields) error {
		return f.Validate("SPORT", now, time.Time{}, now, 1)
	}
	if err := validate(base); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		max  int
		set  func(*RecruitmentFields, string)
	}{
		{"title", 40, func(f *RecruitmentFields, s string) { f.Title = s }},
		{"description", 2000, func(f *RecruitmentFields, s string) { f.Description = s }},
		{"location", 100, func(f *RecruitmentFields, s string) { f.Location = s }},
		{"time_note", 100, func(f *RecruitmentFields, s string) { f.TimeNote = s }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := base
			tc.set(&f, strings.Repeat("字", tc.max))
			if err := validate(f); err != nil {
				t.Fatal(err)
			}
			for _, invalid := range []string{"", " 　", strings.Repeat("字", tc.max+1)} {
				tc.set(&f, invalid)
				if validate(f) == nil {
					t.Fatal("accepted blank or overlong text")
				}
			}
		})
	}
}
