package infrastructure

import (
	"csu-teamup/internal/modules/campus/domain"
	"csu-teamup/internal/shared"
	"errors"
	"gorm.io/gorm"
)

func SelectCampus(tx *gorm.DB, school, campus shared.ID, dst *domain.Campus) error {
	err := tx.Table("campuses").Select("campuses.*").Joins("JOIN schools ON campuses.school_id=schools.id").Joins("JOIN cities ON campuses.city_id=cities.id").
		Where("campuses.id=? AND schools.id=? AND campuses.enabled AND schools.enabled AND cities.enabled", campus, school).Take(dst).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return shared.Problem(422, "invalid_campus")
	}
	return err
}

func FindIdentity(tx *gorm.DB, id shared.ID) (domain.Identity, error) {
	var i domain.Identity
	if id == 0 {
		return i, nil
	}
	err := tx.Where("user_id = ?", id).Take(&i).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = nil
	}
	return i, err
}
