package infrastructure

import (
	"csu-teamup/internal/modules/campus/domain"
	"gorm.io/gorm"
)

func Migrate(tx *gorm.DB) error {
	return tx.AutoMigrate(&domain.City{}, &domain.School{}, &domain.Campus{}, &domain.Category{}, &domain.SchoolSuggestion{}, &domain.Identity{}, &domain.Verification{})
}

func AddConstraints(tx *gorm.DB) error {
	for _, statement := range []string{
		"CREATE UNIQUE INDEX one_pending_verification ON verifications(user_id) WHERE status='PENDING'",
	} {
		if err := tx.Exec(statement).Error; err != nil {
			return err
		}
	}
	return nil
}

func MigrateRevokedVerifications(tx *gorm.DB) error {
	return tx.Exec(`UPDATE verifications v SET status='REVOKED', version=v.version+1
		FROM identities i WHERE i.verification_id=v.id AND i.revoked_at IS NOT NULL AND v.status='APPROVED'`).Error
}

func Seed(tx *gorm.DB) error {
	for code, name := range map[string]string{"COMPETITION": "竞赛", "SPORT": "运动", "GAME": "游戏", "STUDY": "学习", "OTHER": "其他"} {
		if err := tx.Create(&domain.Category{Code: code, Name: name, Enabled: true, SchemaVersion: 1}).Error; err != nil {
			return err
		}
	}

	return nil
}
