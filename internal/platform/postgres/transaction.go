package postgres

import (
	"errors"

	"csu-teamup/internal/shared"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func Missing(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return shared.ErrMissing
	}
	return err
}

func Lock(tx *gorm.DB, dst any, id shared.ID) error {
	return Missing(tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(dst, "id = ?", id).Error)
}

const IdentityWriteLock = "SELECT pg_advisory_xact_lock(82179529)"

const TeamWriteLock = "SELECT pg_advisory_xact_lock_shared(82179529)"
