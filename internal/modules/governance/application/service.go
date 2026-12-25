package application

import (
	"context"
	"time"

	accountdomain "csu-teamup/internal/modules/account/domain"
	assetdomain "csu-teamup/internal/modules/asset/domain"
	campusdomain "csu-teamup/internal/modules/campus/domain"
	notificationdomain "csu-teamup/internal/modules/notification/domain"
	recruitmentdomain "csu-teamup/internal/modules/recruitment/domain"
	"csu-teamup/internal/platform/security"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

type Service struct {
	Cipher       security.Cipher
	Bindings     assetBindings
	DB           *gorm.DB
	ID           func() shared.ID
	Limiter      security.Limiter
	Account      accountService
	Asset        assetService
	Campus       campusService
	Notification notificationService
	Recruitment  recruitmentService
}

type accountService interface {
	LockUserStatus(tx *gorm.DB, id shared.ID) (string, error)
	RequireActive(tx *gorm.DB, id shared.ID) error
	ConsumeEmail(ctx context.Context, user shared.ID, p accountdomain.EmailProof, purpose string) (string, error)
}

type assetService interface {
	FetchAsset(ctx context.Context, a assetdomain.Asset) (assetdomain.File, error)
}

type campusService interface {
	Identity(tx *gorm.DB, id shared.ID) (campusdomain.Identity, error)
}

type notificationService interface {
	ReviewMail(tx *gorm.DB) (notificationdomain.ReviewMailSetting, error)
	SetReviewMail(tx *gorm.DB, enabled bool, version int) (notificationdomain.ReviewMailSetting, error)
	StartReviewQQ(tx *gorm.DB, version int, now time.Time) (notificationdomain.QQBinding, error)
	ListenReviewQQ(binding notificationdomain.QQBinding)
	ActivateReviewQQ(tx *gorm.DB, version int, code string, now time.Time) (notificationdomain.ReviewMailSetting, error)
	Notify(tx *gorm.DB, user shared.ID, kind string, ref, recruit shared.ID) error
}

type recruitmentService interface {
	PublicProfile(ctx context.Context, viewer, target, recruit shared.ID) (accountdomain.Profile, error)
	ContactAccess(tx *gorm.DB, user, id shared.ID) (recruitmentdomain.Recruitment, error)
	ContactValues(tx *gorm.DB, id shared.ID) ([]recruitmentdomain.ContactView, error)
	Readable(tx *gorm.DB, user, id shared.ID) (recruitmentdomain.Recruitment, recruitmentdomain.Membership, error)
}

type assetBindings interface {
	AssetIDs(tx *gorm.DB, purpose string, parent shared.ID) ([]string, error)
	BindAssets(tx *gorm.DB, user, parent shared.ID, purpose string, ids []shared.ID) error
	ExtendAssets(tx *gorm.DB, purpose string, parent shared.ID, until time.Time) error
}
