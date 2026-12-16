package application

import (
	"strings"
	"testing"
	"time"

	"csu-teamup/internal/modules/recruitment/domain"
)

func TestMemberSummaryUsesOnlyChangedPublicTerms(t *testing.T) {
	before := domain.RecruitmentFields{
		Description: "不应出现在通知中", Requirements: "自备球拍", FeeType: "FREE",
		TimeType: "FLEXIBLE", TimeNote: "请在活动前与队长确认时间",
		LocationType: "OFFLINE", Location: "南区体育馆",
	}
	after := before
	after.FeeType, after.FeeNote, after.Requirements = "AA", "每人约 20 元", ""
	summary := func() string {
		impact := AdmissionImpact{
			Before: &editFields{RecruitmentFields: before}, After: &editFields{RecruitmentFields: after},
			Members: 1,
		}
		return impact.memberSummary(changedTerms(domain.Recruitment{RecruitmentFields: before}, after))
	}
	if got := summary(); got != "费用从「免费」改为「AA · 每人约 20 元」。参与要求从「自备球拍」改为「未填写额外要求」" {
		t.Fatalf("unexpected fee notice %q", got)
	}
	after = before
	after.TimeType = "RECURRING"
	if got := summary(); !strings.Contains(got, "时间待定") || !strings.Contains(got, "周期活动") {
		t.Fatalf("time mode change missing from %q", got)
	}
	first := time.Date(2027, 1, 3, 16, 30, 0, 0, time.UTC)
	end := first.Add(time.Hour)
	after.TimeType, after.StartAt, after.EndAt = "WEEKLY", &first, &end
	after.RepeatUntil, after.TimeNote = "2027-01-18", ""
	after.LocationType, after.Location = "ONLINE", "线上"
	got := summary()
	for _, value := range []string{"2027-01-04 00:30", "01:30", "每周", "2027-01-18", "线下 · 南区体育馆", "线上"} {
		if !strings.Contains(got, value) {
			t.Errorf("%q missing from %q", value, got)
		}
	}
}
