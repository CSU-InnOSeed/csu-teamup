package infrastructure

import (
	"csu-teamup/internal/modules/account/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func Migrate(tx *gorm.DB) error {
	return tx.AutoMigrate(&domain.User{}, &domain.Admin{}, &domain.Role{}, &domain.Permission{}, &domain.AdminRole{}, &domain.RolePermission{})
}

func Seed(tx *gorm.DB) error {
	for role, permissions := range roles {
		if err := tx.Create(&domain.Role{Code: role}).Error; err != nil {
			return err
		}
		for _, p := range permissions {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&domain.Permission{Code: p}).Error; err != nil {
				return err
			}
			if err := tx.Create(&domain.RolePermission{RoleCode: role, PermissionCode: p}).Error; err != nil {
				return err
			}
		}
	}

	return nil
}

var roles = map[string][]string{
	"SYSTEM":           {"rbac:manage", "dictionary:manage", "audit:read", "overview:read", "jobs:manage"},
	"VERIFIER":         {"verification:read", "verification:material", "verification:decide", "verification:revoke", "overview:read"},
	"MODERATOR":        {"recruitment:moderate", "report:manage", "dictionary:manage", "overview:read"},
	"USER_ADMIN":       {"user:manage", "appeal:manage", "overview:read"},
	"CONTACT_REVIEWER": {"contact:review"},
}
