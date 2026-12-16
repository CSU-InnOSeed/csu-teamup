package domain

import (
	"fmt"
	"strings"
	"time"

	"csu-teamup/internal/shared"
)

// A concrete selection of a general seat differs from an unanswered question
// on a record created before a competition enabled a plan.
const GeneralRole = "general"

type Role struct {
	ID            string `json:"id,omitempty" gorm:"column:role_id"`
	Name          string `json:"name"`
	Skills        string `json:"skills,omitempty"`
	Target        int    `json:"target"`
	ExternalCount int    `json:"external_count"`
	Owner         bool   `json:"owner,omitempty"`
}

type RoleAvailability struct {
	Role
	Members   int `json:"members"`
	Reserved  int `json:"reserved"`
	Offered   int `json:"-"`
	Remaining int `json:"remaining"`
}

func (f RecruitmentFields) OwnerRole() string {
	for _, role := range f.RolePlan {
		if role.Owner {
			return role.ID
		}
	}
	return ""
}

func (f RecruitmentFields) Role(id string) (Role, bool) {
	general := Role{ID: GeneralRole, Name: "暂不分岗", Target: f.Capacity, ExternalCount: f.ExternalCount}
	for _, role := range f.RolePlan {
		if role.ID == id {
			return role, true
		}
		general.Target -= role.Target
		general.ExternalCount -= role.ExternalCount
	}
	if id == GeneralRole && len(f.RolePlan) > 0 && general.Target > 0 {
		return general, true
	}
	return Role{}, false
}

// ValidateRoles edits only the captain's own assignment. Other students keep
// their existing assignment, including an unassigned place on a legacy team.
// New IDs derive from the version being committed so a preview and its save
// agree, and a deleted position can never be resurrected by its old name.
func (f *RecruitmentFields) ValidateRoles(category string, version int, before []RoleAvailability, members int) error {
	if len(f.RolePlan) == 0 && len(before) == 0 {
		return nil
	}
	if category != "COMPETITION" || len(f.RolePlan) > f.Capacity {
		return shared.Problem(422, "role_plan_invalid")
	}
	occupied := make(map[string]int)
	unassigned := members - 1 + f.ExternalCount
	for _, role := range before {
		if role.ID == GeneralRole {
			unassigned += role.Offered
			continue
		}
		n := role.Members
		if role.Owner {
			n--
		}
		occupied[role.ID] = n + role.Offered
		unassigned -= n
	}
	seen := map[string]bool{}
	total, external := 0, 0
	owner := false
	for i := range f.RolePlan {
		role := &f.RolePlan[i]
		role.Name, role.Skills = strings.TrimSpace(role.Name), strings.TrimSpace(role.Skills)
		name := strings.ToLower(role.Name)
		if seen[name] || !shared.ValidLength(role.Name, 1, 30) || role.Name == "暂不分岗" || !shared.ValidLength(role.Skills, 0, 200) ||
			role.Target < 1 || role.Target > f.Capacity || role.ExternalCount < 0 || role.ExternalCount > role.Target || (role.Owner && owner) {
			return shared.Problem(422, "role_plan_invalid")
		}
		seen[name] = true
		if role.ID == "" {
			role.ID = fmt.Sprintf("v%d-%d", version, i+1)
		} else if _, ok := occupied[role.ID]; !ok {
			return shared.Problem(409, "role_changed")
		}
		count := occupied[role.ID] + role.ExternalCount
		delete(occupied, role.ID)
		if role.Owner {
			owner = true
			count++
		}
		if count > role.Target {
			return shared.Problem(409, "role_occupied")
		}
		total += role.Target
		external += role.ExternalCount
	}
	for _, n := range occupied {
		if n > 0 {
			return shared.Problem(409, "role_occupied")
		}
	}
	if !owner {
		unassigned++
	}
	if external > f.ExternalCount || total+unassigned-external > f.Capacity {
		return shared.Problem(422, "role_capacity")
	}
	return nil
}

type RoleOffer struct {
	ID            shared.ID  `json:"id,string" gorm:"primaryKey;autoIncrement:false"`
	RecruitmentID shared.ID  `json:"recruitment_id,string" gorm:"index"`
	OwnerID       shared.ID  `json:"owner_id,string"`
	UserID        shared.ID  `json:"user_id,string" gorm:"index"`
	ApplicationID shared.ID  `json:"application_id,string,omitempty"`
	MembershipID  shared.ID  `json:"membership_id,string,omitempty"`
	FromID        string     `json:"from_id"`
	FromName      string     `json:"from_name"`
	ToID          string     `json:"to_id"`
	ToName        string     `json:"to_name"`
	Skills        string     `json:"skills"`
	Message       string     `json:"message"`
	TermsVersion  int        `json:"terms_version"`
	Status        string     `json:"status"`
	CreatedAt     time.Time  `json:"created_at"`
	ExpiresAt     time.Time  `json:"expires_at"`
	DecidedAt     *time.Time `json:"decided_at,omitempty"`
}
