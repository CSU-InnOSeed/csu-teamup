package application

import (
	"context"
	"time"

	accountdomain "csu-teamup/internal/modules/account/domain"
	chatdomain "csu-teamup/internal/modules/chat/domain"
	recruitmentdomain "csu-teamup/internal/modules/recruitment/domain"
	"csu-teamup/internal/platform/security"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

type Service struct {
	OnBlock       func(*gorm.DB, shared.ID, shared.ID) error
	MayBlock      func(*gorm.DB, shared.ID, shared.ID) (bool, error)
	DB            *gorm.DB
	ID            func() shared.ID
	Cipher        security.Cipher
	Redis         KV
	Account       accountService
	Recruitment   recruitmentService
	Realtime      realtimeService
	Notifications interface {
		ChatMail(*gorm.DB, shared.ID, shared.ID, shared.ID, shared.ID) error
	}
	Limit func(context.Context, string, time.Duration, int) error
}

type accountService interface {
	RequireActive(tx *gorm.DB, id shared.ID) error
	Profile(tx *gorm.DB, user shared.ID) (accountdomain.Profile, error)
}

type recruitmentService interface {
	ApplicantForChat(tx *gorm.DB, user, id shared.ID) (shared.ID, shared.ID, error)
	ReadableTitles(tx *gorm.DB, user shared.ID, ids []shared.ID) (map[shared.ID]string, error)
	Readable(tx *gorm.DB, user, id shared.ID) (recruitmentdomain.Recruitment, recruitmentdomain.Membership, error)
}

type KV interface {
	Get(context.Context, string) (string, error)
	Set(context.Context, string, string, int64) error
	Delete(context.Context, string) error
	Take(context.Context, string) (string, error)
}

// realtimeService is implemented by the WebSocket hub. It is optional: the
// REST API remains the source of truth when no hub is configured.
type realtimeService interface {
	MessageCreated(recipients []shared.ID, message chatdomain.ChatMessage)
	ConversationCreated(recipient, conversation, recruitment, peer shared.ID)
	ConversationRead(recipient, conversation, reader, lastRead shared.ID)
}

type ConversationView struct {
	chatdomain.ChatConversation
	Muted                 bool                  `json:"muted"`
	CanSend               bool                  `json:"can_send"`
	BlockedByMe           bool                  `json:"blocked_by_me"`
	CanViewProfile        bool                  `json:"can_view_profile"`
	Peer                  accountdomain.Profile `json:"peer"`
	MyLastReadMessageID   shared.ID             `json:"my_last_read_message_id,string,omitempty"`
	PeerLastReadMessageID shared.ID             `json:"peer_last_read_message_id,string,omitempty"`
	UnreadCount           int64                 `json:"unread_count"`
}

type MessagePage struct {
	Items   []chatdomain.ChatMessage `json:"items"`
	HasMore bool                     `json:"has_more"`
}

type UnreadView struct {
	Messages      int64 `json:"messages"`
	Conversations int64 `json:"conversations"`
}

type SendInput struct {
	Body     string `json:"body"`
	ClientID string `json:"client_id"`
}

type ReadInput struct {
	MessageID shared.ID `json:"message_id,string"`
}
