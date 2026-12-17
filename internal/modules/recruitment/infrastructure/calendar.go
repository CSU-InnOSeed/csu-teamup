package infrastructure

import (
	"csu-teamup/internal/modules/recruitment/domain"
	"gorm.io/gorm"
)

func MigrateCalendar(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&domain.Occurrence{}, &domain.Attendance{}, &domain.CalendarPreferences{}, &domain.StartReminder{}); err != nil {
		return err
	}
	// Do not alter unrelated columns that are already referenced by live views.
	for _, ddl := range []string{
		"ALTER TABLE recruitments ADD COLUMN IF NOT EXISTS weekday bigint NOT NULL DEFAULT 0",
		"ALTER TABLE recruitments ADD COLUMN IF NOT EXISTS repeat_until text NOT NULL DEFAULT ''",
		`INSERT INTO occurrences(id,recruitment_id,ordinal,start_at,end_at,version,status,updated_at)
  SELECT id,id,1,start_at,end_at,1,CASE WHEN activity_status='CANCELLED' THEN 'CANCELLED' ELSE 'SCHEDULED' END,created_at FROM recruitments
  WHERE time_type='FIXED' AND start_at IS NOT NULL AND end_at>start_at ON CONFLICT DO NOTHING`,
		`CREATE UNIQUE INDEX IF NOT EXISTS scheduled_slot ON occurrences(recruitment_id,ordinal) WHERE status='SCHEDULED'`,
		`CREATE INDEX IF NOT EXISTS reminder_window ON occurrences(start_at,recruitment_id) WHERE status='SCHEDULED'`,
	} {
		if err := tx.Exec(ddl).Error; err != nil {
			return err
		}
	}
	return nil
}

func MigratePlaces(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&domain.Occurrence{}); err != nil {
		return err
	}
	return tx.Exec(`UPDATE occurrences AS o SET location=r.location, location_type=r.location_type
		FROM recruitments r WHERE o.recruitment_id=r.id AND o.location_type=''`).Error
}
