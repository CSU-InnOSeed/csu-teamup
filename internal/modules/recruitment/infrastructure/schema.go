package infrastructure

import (
	"csu-teamup/internal/modules/recruitment/domain"
	"gorm.io/gorm"
)

func Migrate(tx *gorm.DB) error {
	return tx.AutoMigrate(&domain.Recruitment{}, &domain.Draft{}, &domain.Application{}, &domain.Membership{}, &domain.Transfer{}, &domain.Contact{}, &domain.Idempotency{})
}

func MigrateTemplates(tx *gorm.DB) error {
	return tx.AutoMigrate(&domain.RecruitmentTemplate{})
}

func MigrateFollowing(tx *gorm.DB) error {
	return tx.AutoMigrate(&domain.Favorite{}, &domain.FavoriteEvent{}, &domain.Subscription{}, &domain.SubscriptionMatch{})
}

func MigrateStartAfter(tx *gorm.DB) error {
	for _, table := range []string{"subscriptions", "discovery_resumes"} {
		if err := tx.Exec("ALTER TABLE " + table + " ADD COLUMN IF NOT EXISTS start_after text NOT NULL DEFAULT ''").Error; err != nil {
			return err
		}
	}
	return nil
}

func MigrateSearch(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&domain.Subscription{}, &domain.DiscoveryResume{}); err != nil {
		return err
	}
	return migrateSubscriptionScopes(tx)
}

func MigrateResumes(tx *gorm.DB) error {
	return tx.AutoMigrate(&domain.ResumeIntent{})
}

func MigrateApplications(tx *gorm.DB) error {
	return tx.AutoMigrate(&domain.Application{})
}

func AddConstraints(tx *gorm.DB) error {
	for _, statement := range []string{
		"CREATE UNIQUE INDEX one_pending_application ON applications(recruitment_id,user_id) WHERE status='PENDING'",
		"CREATE UNIQUE INDEX one_membership ON memberships(recruitment_id,user_id) WHERE left_at IS NULL",
		"CREATE UNIQUE INDEX one_recruitment_owner ON memberships(recruitment_id) WHERE left_at IS NULL AND role='OWNER'",
		"CREATE UNIQUE INDEX one_pending_transfer ON transfers(recruitment_id) WHERE status='PENDING'",
		"CREATE INDEX recruitment_feed ON recruitments(created_at DESC,id DESC) WHERE moderation_status='NORMAL' AND activity_status='ACTIVE' AND recruit_status='OPEN'",
		"ALTER TABLE recruitments ADD CONSTRAINT recruitment_capacity CHECK (capacity BETWEEN 2 AND 100 AND member_count >= 1 AND external_count >= 0 AND member_count + external_count <= capacity)",
	} {
		if err := tx.Exec(statement).Error; err != nil {
			return err
		}
	}
	return nil
}
