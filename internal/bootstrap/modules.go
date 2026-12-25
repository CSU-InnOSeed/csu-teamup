package bootstrap

import (
	account "csu-teamup/internal/modules/account/application"
	asset "csu-teamup/internal/modules/asset/application"
	assetstore "csu-teamup/internal/modules/asset/infrastructure"
	campus "csu-teamup/internal/modules/campus/application"
	chat "csu-teamup/internal/modules/chat/application"
	chatrealtime "csu-teamup/internal/modules/chat/realtime"
	governance "csu-teamup/internal/modules/governance/application"
	notification "csu-teamup/internal/modules/notification/application"
	recruitment "csu-teamup/internal/modules/recruitment/application"
	"csu-teamup/internal/platform/security"
	"csu-teamup/internal/shared"

	"github.com/bwmarrin/snowflake"
	"gorm.io/gorm"
)

type Dependencies struct {
	DB                    *gorm.DB
	Node                  *snowflake.Node
	Redis                 account.KV
	SMS                   account.Sender
	Mail                  account.Sender
	Objects               asset.Objects
	Secret                []byte
	DataKey               []byte
	SingleLogin           bool
	Website               string
	AdminWebsite          string
	VerificationReviewers []string
	QQ                    notification.QQBot
}

type Modules struct {
	Account      *account.Service
	Asset        *asset.Service
	Campus       *campus.Service
	Chat         *chat.Service
	ChatHub      *chatrealtime.Hub
	Governance   *governance.Service
	Notification *notification.Service
	Recruitment  *recruitment.Service
	limiter      security.Limiter
}

func Assemble(d Dependencies) Modules {
	nextID := func() shared.ID { return shared.ID(d.Node.Generate().Int64()) }
	cipher := security.Cipher{Key: d.DataKey}
	limiter := security.Limiter{Redis: d.Redis, Cipher: cipher}
	bindings := assetstore.Bindings{}

	accounts := &account.Service{Bindings: bindings, DB: d.DB, ID: nextID, Cipher: cipher, Redis: d.Redis, SMS: d.SMS, Mail: d.Mail, Secret: d.Secret, SingleLogin: d.SingleLogin}
	mailer, _ := d.Mail.(notification.Mailer)
	notifications := &notification.Service{DB: d.DB, ID: nextID, Cipher: cipher, Website: d.Website, Mailer: mailer}
	notifications.AdminWebsite = d.AdminWebsite
	notifications.VerificationReviewers = d.VerificationReviewers
	notifications.QQ = d.QQ
	assets := &asset.Service{DB: d.DB, ID: nextID, Objects: d.Objects}
	campuses := &campus.Service{Bindings: bindings, DB: d.DB, ID: nextID, Cipher: cipher, Limiter: limiter, Redis: d.Redis, Account: accounts, Notification: notifications}
	govern := &governance.Service{Bindings: bindings, DB: d.DB, ID: nextID, Limiter: limiter, Account: accounts, Asset: assets, Campus: campuses, Notification: notifications}
	teams := &recruitment.Service{Asset: assets, Bindings: bindings, DB: d.DB, ID: nextID, Cipher: cipher, Account: accounts, Campus: campuses, Governance: govern, Notification: notifications}
	hub := chatrealtime.NewHub()
	chats := &chat.Service{DB: d.DB, ID: nextID, Cipher: cipher, Redis: d.Redis, Account: accounts, Recruitment: teams, Realtime: hub, Limit: limiter.Limit}

	chats.Notifications = notifications
	teams.Website = d.Website
	chats.MayBlock, chats.OnBlock = teams.MayBlock, teams.OnBlock
	notifications.Eligible = teams.EligibleMail
	govern.Cipher = cipher
	accounts.Asset, accounts.Notification = assets, notifications
	accounts.Campus, accounts.Governance, accounts.Recruitment = campuses, govern, teams
	accounts.Chat = chats
	campuses.Governance, campuses.Recruitment = govern, teams
	assets.Governance, assets.Recruitment = govern, teams
	govern.Recruitment = teams

	return Modules{Account: accounts, Asset: assets, Campus: campuses, Chat: chats, ChatHub: hub, Governance: govern, Notification: notifications, Recruitment: teams, limiter: limiter}
}
