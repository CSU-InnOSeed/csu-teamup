package domain

import "testing"

func TestCompetitionPlan(t *testing.T) {
	f := RecruitmentFields{Capacity: 3, RolePlan: []Role{{Name: "编程", Target: 1}, {Name: "设计", Target: 1}}}
	if err := f.ValidateRoles("COMPETITION", 1, nil, 1); err != nil {
		t.Fatal(err)
	}
	old := []RoleAvailability{{Role: f.RolePlan[0], Members: 1}, {Role: f.RolePlan[1], Reserved: 1, Offered: 1}, {Role: Role{ID: GeneralRole, Owner: true}, Members: 1}}
	f.RolePlan[0].Name = "研发"
	if err := f.ValidateRoles("COMPETITION", 2, old, 2); err != nil || f.RolePlan[0].ID != old[0].ID {
		t.Fatal("rename failed", err)
	}
	for _, invalid := range []RecruitmentFields{
		{Capacity: 3, RolePlan: f.RolePlan[1:]},
		{Capacity: 3, RolePlan: f.RolePlan[:1]},
		{Capacity: 3, RolePlan: []Role{{Name: "开发", Target: 1}, {Name: " 开发 ", Target: 1}}},
		{Capacity: 3, RolePlan: []Role{{Name: "开发", Target: 0}}},
		{Capacity: 3, RolePlan: []Role{{Name: "开发", Target: 2, ExternalCount: 1}}},
		{Capacity: 3, RolePlan: []Role{{Name: "开发", Target: 3}}},
	} {
		var previous []RoleAvailability
		if invalid.RolePlan[0].ID != "" {
			previous = old
		}
		if err := invalid.ValidateRoles("COMPETITION", 2, previous, 1); err == nil {
			t.Fatalf("invalid plan %+v", invalid)
		}
	}
	f.RolePlan[0].Owner = true
	if err := f.ValidateRoles("COMPETITION", 2, old, 2); err == nil {
		t.Fatal("owner took an occupied role")
	}
	g := RecruitmentFields{Capacity: 3, ExternalCount: 1, RolePlan: []Role{{Name: "设计", Target: 2, ExternalCount: 1, Owner: true}, {Name: "开发", Target: 1}}}
	if err := g.ValidateRoles("COMPETITION", 1, nil, 1); err != nil {
		t.Fatal(err)
	}
	if err := g.ValidateRoles("SPORT", 1, nil, 1); err == nil {
		t.Fatal("non-competition plan accepted")
	}
}
