package application

import (
	"context"
	"io"

	accountdomain "csu-teamup/internal/modules/account/domain"
	recruitmentdomain "csu-teamup/internal/modules/recruitment/domain"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

type Service struct {
	DB          *gorm.DB
	ID          func() shared.ID
	Objects     Objects
	Governance  governanceService
	Recruitment recruitmentService
}

type governanceService interface {
	Audit(tx *gorm.DB, admin shared.ID, action string, object shared.ID, reason string) error
}

type recruitmentService interface {
	PublicProfile(ctx context.Context, viewer, target, recruit shared.ID) (accountdomain.Profile, error)
	ContactAccess(tx *gorm.DB, user, id shared.ID) (recruitmentdomain.Recruitment, error)
	Readable(tx *gorm.DB, user, id shared.ID) (recruitmentdomain.Recruitment, recruitmentdomain.Membership, error)
}

type Objects interface {
	Put(context.Context, string, string, []byte) error
	Get(context.Context, string) (io.ReadCloser, error)
	Delete(context.Context, string) error
}
