package application

import (
	"context"
	recruitmentdomain "csu-teamup/internal/modules/recruitment/domain"

	campusdomain "csu-teamup/internal/modules/campus/domain"
	"csu-teamup/internal/platform/security"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

type Service struct {
	Notification interface {
		privacyContributor
		Notify(*gorm.DB, shared.ID, string, shared.ID, shared.ID) error
	}
	Asset       privacyContributor
	Chat        privacyContributor
	Bindings    assetBindings
	DB          *gorm.DB
	ID          func() shared.ID
	Cipher      security.Cipher
	Redis       KV
	SMS         Sender
	Mail        Sender
	Secret      []byte
	SingleLogin bool
	Campus      campusService
	Governance  governanceService
	Recruitment recruitmentService
}

type campusService interface {
	EraseUserData(tx *gorm.DB, user shared.ID) error
	MyVerification(ctx context.Context, user shared.ID) (map[string]any, error)
	Identity(tx *gorm.DB, id shared.ID) (campusdomain.Identity, error)
}

type governanceService interface {
	EraseUserData(tx *gorm.DB, user shared.ID) error
	Audit(tx *gorm.DB, admin shared.ID, action string, object shared.ID, reason string) error
}

type recruitmentService interface {
	AccountCounts(db *gorm.DB, user shared.ID) (recruitmentdomain.AccountCounts, error)
	DetachUser(tx *gorm.DB, user shared.ID, removed bool, reason string) error
	EnsureNoActiveOwnership(tx *gorm.DB, user shared.ID) error
	HideOwned(tx *gorm.DB, user shared.ID) error
	EraseUserData(tx *gorm.DB, user shared.ID) error
}

type KV interface {
	Eval(context.Context, string, []string, []string) (int64, error)
	Get(context.Context, string) (string, error)
	Set(context.Context, string, string, int64) error
	Delete(context.Context, string) error
	Take(context.Context, string) (string, error)
}

type Sender interface {
	Send(context.Context, string, string, string, string) error
}

type assetBindings interface {
	ReplaceAssets(tx *gorm.DB, user, parent shared.ID, purpose string, ids []shared.ID) error
}

type privacyContributor interface {
	EraseUserData(tx *gorm.DB, user shared.ID) error
}
