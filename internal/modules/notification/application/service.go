package application

import (
	"context"
	"csu-teamup/internal/modules/notification/domain"
	"csu-teamup/internal/platform/security"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
	"time"
)

type Mailer interface {
	SendNotice(context.Context, string, string, string) error
}

type QQBot interface {
	AppID() string
	WaitGroup(ctx context.Context, command string, ready func() error) (string, error)
	Send(ctx context.Context, group, message string) error
}

type Service struct {
	DB                    *gorm.DB
	ID                    func() shared.ID
	Cipher                security.Cipher
	Mailer                Mailer
	QQ                    QQBot
	Website               string
	AdminWebsite          string
	VerificationReviewers []string
	Eligible              func(*gorm.DB, domain.MailTask, time.Time) (bool, error)
}
