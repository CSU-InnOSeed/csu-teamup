package application

import (
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

type Service struct {
	DB *gorm.DB
	ID func() shared.ID
}
