package application

import (
	"csu-teamup/internal/modules/recruitment/domain"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

// role_availability and team_availability both use the same eligibility and
// queue predicates. Never count an assignment again as another person.
func loadRoles(tx *gorm.DB, r *domain.Recruitment) error {
	r.RoleAvailability = nil
	if len(r.RolePlan) == 0 {
		return nil
	}
	if err := tx.Table("role_availability").Where("recruitment_id=?", r.ID).Order("position").Scan(&r.RoleAvailability).Error; err != nil {
		return err
	}
	for i := range r.RolePlan {
		r.RolePlan[i].Owner = false
		for _, seat := range r.RoleAvailability {
			if seat.ID == r.RolePlan[i].ID {
				r.RolePlan[i].Owner = seat.Owner
			}
		}
	}
	return nil
}

func roleSeat(r domain.Recruitment, id string, allowFull bool) (string, error) {
	if len(r.RolePlan) == 0 && id == "" {
		return "", nil
	}
	for _, seat := range r.RoleAvailability {
		if seat.ID == id && seat.Target > 0 {
			if seat.Remaining == 0 && !allowFull {
				return "", shared.Problem(409, "role_full")
			}
			return seat.Name, nil
		}
	}
	return "", shared.Problem(409, "role_changed")
}

func (c Commands) prepareRoles(r *domain.Recruitment, next *domain.RecruitmentFields) error {
	if err := loadRoles(c.tx, r); err != nil {
		return err
	}
	// Preserve an existing plan on a partial legacy edit. An explicit empty
	// array is the only request to turn a plan off.
	if next.RolePlan == nil {
		next.RolePlan = r.RolePlan
	}
	if len(r.RolePlan) == 0 && len(next.RolePlan) > 0 {
		var reserved int64
		if err := c.tx.Table("eligible_waiters").Where("recruitment_id=? AND status='OFFERED' AND running", r.ID).Count(&reserved).Error; err != nil {
			return err
		}
		if reserved > 0 {
			return shared.Problem(409, "role_occupied")
		}
	}
	return next.ValidateRoles(r.Category, r.Version+1, r.RoleAvailability, r.MemberCount)
}

func roleChanged(previous, next domain.RecruitmentFields, id string) bool {
	if (len(previous.RolePlan) == 0) != (len(next.RolePlan) == 0) {
		return true
	}
	old, was := previous.Role(id)
	current, is := next.Role(id)
	return was != is || old.Name != current.Name || old.Skills != current.Skills
}

func roleTermsChanged(previous, next domain.RecruitmentFields) bool {
	if (len(previous.RolePlan) == 0) != (len(next.RolePlan) == 0) {
		return true
	}
	for _, role := range previous.RolePlan {
		if roleChanged(previous, next, role.ID) {
			return true
		}
	}
	return roleChanged(previous, next, domain.GeneralRole)
}

func updateRoleOffers(tx *gorm.DB, r domain.Recruitment, impact AdmissionImpact, changed string) error {
	if len(r.RolePlan) == 0 && len(impact.previous.RolePlan) == 0 {
		return nil
	}
	if err := tx.Model(&domain.RoleOffer{}).Where("recruitment_id=? AND status='PENDING' AND application_id<>0 AND expires_at>?", r.ID, r.Deadline).Update("expires_at", r.Deadline).Error; err != nil {
		return err
	}
	if !impact.Critical {
		return nil
	}
	if changed == "岗位分工" && impact.Before != nil {
		var offers []domain.RoleOffer
		if err := tx.Where("recruitment_id=? AND status='PENDING' AND terms_version=?", r.ID, r.TermsVersion-1).Find(&offers).Error; err != nil {
			return err
		}
		for _, o := range offers {
			if roleChanged(impact.Before.RecruitmentFields, r.RecruitmentFields, o.FromID) || roleChanged(impact.Before.RecruitmentFields, r.RecruitmentFields, o.ToID) {
				continue
			}
			if err := tx.Model(&o).Update("terms_version", r.TermsVersion).Error; err != nil {
				return err
			}
		}
	}
	return closeRoleOffers(tx, r.ID, "INVALIDATED", "terms_version<>?", r.TermsVersion)
}

// Preview the same per-position priority as the live queue after this edit.
// admissionRow deliberately excludes the captain from the member rows.
func matchedWaiters(next domain.RecruitmentFields, rows []admissionRow, critical bool) int {
	free := map[string]int{}
	if general, ok := next.Role(domain.GeneralRole); ok {
		free[domain.GeneralRole] = general.Target - general.ExternalCount
	}
	for _, role := range next.RolePlan {
		free[role.ID] = role.Target - role.ExternalCount
	}
	consume := func(id string) {
		if id == "" {
			id = domain.GeneralRole
		}
		free[id]--
	}
	consume(next.OwnerRole())
	waiting := map[string]int{}
	for _, row := range rows {
		if row.Kind == "member" {
			consume(row.RoleID)
		}
		if row.Kind != "wait" || !row.Eligible || critical && !row.Unchanged {
			continue
		}
		switch row.Status {
		case "OFFERED":
			consume(row.RoleID)
		case "WAITING":
			waiting[row.RoleID]++
		}
	}
	priority := 0
	for id, count := range waiting {
		priority += min(count, max(0, free[id]))
	}
	return priority
}
