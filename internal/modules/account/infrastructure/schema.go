package infrastructure

import (
	"csu-teamup/internal/modules/account/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func Migrate(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&domain.User{}, &domain.Admin{}, &domain.Role{}, &domain.Permission{}, &domain.AdminRole{}, &domain.RolePermission{}); err != nil {
		return err
	}
	// Existing accounts created before password registration keep a NULL
	// username. The partial index only constrains registered accounts and
	// compares names case-insensitively.
	return tx.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_users_username_lower ON users (LOWER(username)) WHERE username IS NOT NULL`).Error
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

// Version 4 is applied to both existing installations and newly seeded databases.
func GrantFeedbackAccess(tx *gorm.DB) error {
	const code = "feedback:manage"
	if err := tx.Create(&domain.Permission{Code: code}).Error; err != nil {
		return err
	}
	return tx.Create(&[]domain.RolePermission{
		{RoleCode: "SYSTEM", PermissionCode: code},
		{RoleCode: "MODERATOR", PermissionCode: code},
	}).Error
}

var roles = map[string][]string{
	"SYSTEM":           {"rbac:manage", "dictionary:manage", "audit:read", "overview:read", "jobs:manage"},
	"VERIFIER":         {"verification:read", "verification:material", "verification:decide", "verification:revoke", "overview:read"},
	"MODERATOR":        {"recruitment:moderate", "report:manage", "dictionary:manage", "overview:read"},
	"USER_ADMIN":       {"user:manage", "appeal:manage", "overview:read"},
	"CONTACT_REVIEWER": {"contact:review"},
}
