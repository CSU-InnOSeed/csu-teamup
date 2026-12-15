package infrastructure

import "gorm.io/gorm"

func MigrateObservations(tx *gorm.DB) error {
	for _, q := range []string{
		"ALTER TABLE users ADD COLUMN IF NOT EXISTS is_test boolean NOT NULL DEFAULT false",
		"ALTER TABLE mail_tasks ADD COLUMN IF NOT EXISTS quiet_delayed boolean NOT NULL DEFAULT false",
		"ALTER TABLE events ADD COLUMN IF NOT EXISTS elapsed_seconds integer",
		"CREATE INDEX IF NOT EXISTS observation_path ON events (type,user_id,reference,created_at)",
		"CREATE INDEX IF NOT EXISTS mail_week ON mail_tasks (created_at,kind)",
		"CREATE INDEX IF NOT EXISTS submitted_week ON applications (created_at,method)",
		"CREATE INDEX IF NOT EXISTS sent_week ON invitations (created_at,status)",
		`CREATE TABLE IF NOT EXISTS wait_vacancies(
  id bigint PRIMARY KEY, recruitment_id bigint NOT NULL,
  mode text NOT NULL, created_at timestamptz NOT NULL,closed_at timestamptz, filled boolean NOT NULL DEFAULT false
 )`,
		"CREATE INDEX IF NOT EXISTS vacancy_active ON wait_vacancies (recruitment_id,id) WHERE closed_at IS NULL",
		"CREATE INDEX IF NOT EXISTS vacancy_week ON wait_vacancies (created_at)",
	} {
		if err := tx.Exec(q).Error; err != nil {
			return err
		}
	}
	return nil
}
