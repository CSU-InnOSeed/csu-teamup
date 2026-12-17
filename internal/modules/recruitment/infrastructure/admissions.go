package infrastructure

import (
	"csu-teamup/internal/modules/recruitment/domain"
	"gorm.io/gorm"
)

// Existing records refer to the current arrangement when this migration runs.
// A future critical edit archives that arrangement as version 1.
func MigrateAdmissions(tx *gorm.DB) error {
	for _, ddl := range []string{
		`ALTER TABLE recruitments ADD COLUMN IF NOT EXISTS terms_version integer NOT NULL DEFAULT 1`,
		`ALTER TABLE applications ADD COLUMN IF NOT EXISTS terms_version integer NOT NULL DEFAULT 1, ADD COLUMN IF NOT EXISTS reconfirm boolean NOT NULL DEFAULT false`,
		`ALTER TABLE invitations ADD COLUMN IF NOT EXISTS terms_version integer NOT NULL DEFAULT 1`,
		`UPDATE invitations x SET expires_at=r.deadline FROM recruitments r WHERE x.recruitment_id=r.id AND x.status='PENDING' AND x.expires_at>r.deadline`,
	} {
		if err := tx.Exec(ddl).Error; err != nil {
			return err
		}
	}
	return tx.AutoMigrate(&domain.AdmissionRevision{})
}
