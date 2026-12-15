package postgres

import (
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

// Observe stores only server-defined event codes and internal identifiers.
// The student event API has a separate allowlist. Both use the existing
// erasure and 90-day retention policy.
func Observe(tx *gorm.DB, user shared.ID, kind string, ref shared.ID, channel string) error {
	return tx.Exec(`INSERT INTO events(id,user_id,type,reference,channel,created_at)
 VALUES(gen_random_uuid()::text,?,?,?,?,?)`, user, kind, ref, channel, shared.Now()).Error
}
