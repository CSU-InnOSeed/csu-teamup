package application

import (
	"context"
	"time"

	governancedomain "csu-teamup/internal/modules/governance/domain"
	"csu-teamup/internal/platform/security"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

type Service struct {
	Bindings assetBindings
	DB       *gorm.DB
	ID       func() shared.ID
	Cipher   security.Cipher
	Redis    interface {
		Get(context.Context, string) (string, error)
		Set(context.Context, string, string, int64) error
		Delete(context.Context, string) error
	}
	Limiter      security.Limiter
	Account      accountService
	Governance   governanceService
	Notification notificationService
	Recruitment  recruitmentService
}

type accountService interface {
	LockUserStatus(tx *gorm.DB, id shared.ID) (string, error)
	RequireActive(tx *gorm.DB, id shared.ID) error
}

type governanceService interface {
	Policy(db *gorm.DB) (governancedomain.Policy, error)
	Audit(tx *gorm.DB, admin shared.ID, action string, object shared.ID, reason string) error
}

type notificationService interface {
	EnqueueVerificationReview(tx *gorm.DB, id shared.ID) error
	Notify(tx *gorm.DB, user shared.ID, kind string, ref, recruit shared.ID) error
}

type recruitmentService interface {
	RecordResumeTargets(tx *gorm.DB, user shared.ID) error
	EnsureNoActiveOwnership(tx *gorm.DB, user shared.ID) error
	PauseOwned(tx *gorm.DB, user shared.ID) error
}

type assetBindings interface {
	AssetIDs(tx *gorm.DB, purpose string, parent shared.ID) ([]string, error)
	BindAssets(tx *gorm.DB, user, parent shared.ID, purpose string, ids []shared.ID) error
	ExtendAssets(tx *gorm.DB, purpose string, parent shared.ID, until time.Time) error
}
