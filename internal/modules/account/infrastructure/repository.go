package infrastructure

import (
	"csu-teamup/internal/modules/account/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"errors"
	"gorm.io/gorm"
)

func RequireActive(tx *gorm.DB, id shared.ID) error {
	var u domain.User
	if err := tx.Take(&u, "id = ? AND status = 'ACTIVE'", id).Error; err != nil {
		return storage.Missing(err)
	}
	return nil
}

func LockUserStatus(tx *gorm.DB, id shared.ID) (string, error) {
	var user domain.User
	err := storage.Lock(tx, &user, id)
	return user.Status, err
}

func RequireSession(tx *gorm.DB, actor domain.Principal) error {
	var user domain.User
	err := tx.Take(&user, "id=? AND status='ACTIVE' AND auth_version=?", actor.ID, actor.Version).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return shared.ErrAuth
	}
	return err
}
