package application

import (
	"strconv"
	"strings"

	"csu-teamup/internal/modules/recruitment/domain"
	"csu-teamup/internal/shared"
)

func (impact AdmissionImpact) memberSummary(changed string) string {
	if changed == "" || impact.Members == 0 || impact.Before == nil || impact.After == nil {
		// Edits to individual occurrences use the calendar notification.
		return ""
	}
	var changes []string
	for _, field := range strings.Split(changed, "、") {
		old, next := impact.Before.publicValue(field), impact.After.publicValue(field)
		changes = append(changes, field+"从「"+old+"」改为「"+next+"」")
	}
	return strings.Join(changes, "。")
}

// Limit the archived text to the public terms of this edit. Never include
// meeting notes, contacts, applications or anyone's calendar conflicts.
func (f editFields) publicValue(field string) string {
	annotate := func(label, note string) string {
		if note == "" || note == label {
			return label
		}
		return label + " · " + note
	}
	switch field {
	case "费用":
		label := map[string]string{"FREE": "免费", "AA": "AA", "OTHER": "其他"}[f.FeeType]
		if label == "" {
			label = "费用待定"
		}
		return annotate(label, f.FeeNote)
	case "参与要求":
		if f.Requirements == "" {
			return "未填写额外要求"
		}
		return f.Requirements
	case "地点":
		if f.LocationType == "ONLINE" {
			return annotate("线上", f.Location)
		}
		return annotate("线下", f.Location)
	case "时间":
		label := "时间待定"
		if f.StartAt != nil {
			const format = "2006-01-02 15:04"
			label = f.StartAt.In(shared.Shanghai()).Format(format)
			if f.EndAt != nil {
				label += " 至 " + f.EndAt.In(shared.Shanghai()).Format(format)
			}
			if f.TimeType == "WEEKLY" {
				label += "，每周一次，截至 " + f.RepeatUntil
			}
		}
		if f.TimeType == "RECURRING" {
			label = "周期活动 · " + label
		}
		return annotate(label, f.TimeNote)
	case "岗位分工":
		if len(f.RolePlan) == 0 {
			return "未启用"
		}
		var roles []string
		for _, role := range f.RolePlan {
			roles = append(roles, annotate(role.Name+" "+strconv.Itoa(role.Target)+" 人", role.Skills))
		}
		if general, ok := f.Role(domain.GeneralRole); ok {
			roles = append(roles, general.Name+" "+strconv.Itoa(general.Target)+" 人")
		}
		return strings.Join(roles, "、")
	}
	return ""
}
