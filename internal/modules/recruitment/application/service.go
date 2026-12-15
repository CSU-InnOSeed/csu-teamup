package application

import (
	"context"
	accountdomain "csu-teamup/internal/modules/account/domain"
	assetdomain "csu-teamup/internal/modules/asset/domain"
	campusdomain "csu-teamup/internal/modules/campus/domain"
	governancedomain "csu-teamup/internal/modules/governance/domain"
	"csu-teamup/internal/platform/security"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
	"time"
)

type Service struct {
	Website      string
	Asset        assetService
	Bindings     assetBindings
	DB           *gorm.DB
	ID           func() shared.ID
	Cipher       security.Cipher
	Account      accountService
	Campus       campusService
	Governance   governanceService
	Notification notificationService
}

type accountService interface {
	RequireSession(tx *gorm.DB, actor accountdomain.Principal) error
	LockUserStatus(tx *gorm.DB, id shared.ID) (string, error)
	RequireActive(tx *gorm.DB, id shared.ID) error
	Profile(tx *gorm.DB, user shared.ID) (accountdomain.Profile, error)
}

type campusService interface {
	Identity(tx *gorm.DB, id shared.ID) (campusdomain.Identity, error)
	RequireCampus(tx *gorm.DB, id shared.ID) (campusdomain.Identity, error)
}

type governanceService interface {
	HasOpenReports(tx *gorm.DB, id shared.ID) (bool, error)
	Policy(db *gorm.DB) (governancedomain.Policy, error)
	Audit(tx *gorm.DB, admin shared.ID, action string, object shared.ID, reason string) error
}

type notificationService interface {
	Notify(tx *gorm.DB, user shared.ID, kind string, ref, recruit shared.ID) error
}

type assetBindings interface {
	AssetIDs(tx *gorm.DB, purpose string, parent shared.ID) ([]string, error)
	BindAssets(tx *gorm.DB, user, parent shared.ID, purpose string, ids []shared.ID) error
	ReplaceAssets(tx *gorm.DB, user, parent shared.ID, purpose string, ids []shared.ID) error
}

type assetService interface {
	FetchAsset(context.Context, assetdomain.Asset) (assetdomain.File, error)
	ReleaseRecruitmentAssets(tx *gorm.DB, id shared.ID, at time.Time) error
}
