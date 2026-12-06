package application

import (
	"csu-teamup/internal/modules/campus/domain"
	campusstore "csu-teamup/internal/modules/campus/infrastructure"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

func (s *Service) Identity(tx *gorm.DB, id shared.ID) (domain.Identity, error) {
	return campusstore.FindIdentity(tx, id)
}

func (s *Service) RequireCampus(tx *gorm.DB, id shared.ID) (domain.Identity, error) {
	if err := s.Account.RequireActive(tx, id); err != nil {
		return domain.Identity{}, err
	}
	i, err := s.Identity(tx, id)
	if err == nil && !i.Valid(shared.Now()) {
		err = shared.ErrCampus
	}
	return i, err
}
