package infrastructure

import (
	"csu-teamup/internal/modules/governance/domain"
	"gorm.io/gorm"
)

func Migrate(tx *gorm.DB) error {
	return tx.AutoMigrate(&domain.Report{}, &domain.Audit{}, &domain.Event{}, &domain.Policy{}, &domain.Appeal{})
}

func MigrateEvidence(tx *gorm.DB) error {
	return tx.AutoMigrate(&domain.ChatEvidence{}, &domain.ChatReceipt{})
}

func MigrateFeedback(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&domain.Feedback{}); err != nil {
		return err
	}
	return tx.Exec("ALTER TABLE feedback ADD FOREIGN KEY (user_id) REFERENCES users(id)").Error
}

func AddConstraints(tx *gorm.DB) error {
	for _, statement := range []string{
		"CREATE UNIQUE INDEX one_open_appeal ON appeals(user_id,type,object_id) WHERE status='OPEN'",
		"CREATE UNIQUE INDEX one_open_report ON reports(user_id,object_type,object_id) WHERE status IN ('OPEN','IN_REVIEW')",
	} {
		if err := tx.Exec(statement).Error; err != nil {
			return err
		}
	}
	return nil
}

func Seed(tx *gorm.DB) error {
	if err := tx.Create(&domain.Policy{ID: 1, Version: 1, VerificationMonths: 12, ReviewTimeoutDays: 30, MaxCapacity: 100}).Error; err != nil {
		return err
	}

	return nil
}
