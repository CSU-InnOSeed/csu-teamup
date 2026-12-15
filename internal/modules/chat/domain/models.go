package domain

import (
	"strings"
	"time"
	"unicode/utf8"

	"csu-teamup/internal/shared"
)

const (
	KindText     = "TEXT"
	MaxBodyRunes = 2000
	PreviewRunes = 80
	MaxClientID  = 64
)

// ChatConversation is a private one-to-one conversation opened from a
// recruitment. UserAID is always the smaller account ID so a pair can only
// exist once per recruitment. The title is snapshotted because the
// recruitment may later be closed, hidden or purged.
type ChatConversation struct {
	ID                 shared.ID  `json:"id,string" gorm:"primaryKey;autoIncrement:false"`
	RecruitmentID      shared.ID  `json:"recruitment_id,string" gorm:"uniqueIndex:chat_conversation_pair,priority:1"`
	RecruitmentTitle   string     `json:"recruitment_title"`
	UserAID            shared.ID  `json:"-" gorm:"uniqueIndex:chat_conversation_pair,priority:2"`
	UserBID            shared.ID  `json:"-" gorm:"uniqueIndex:chat_conversation_pair,priority:3"`
	InitiatedBy        shared.ID  `json:"initiated_by,string"`
	LastMessageID      shared.ID  `json:"last_message_id,string,omitempty"`
	LastMessagePreview string     `json:"last_message_preview,omitempty"`
	LastMessageAt      *time.Time `json:"last_message_at,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

// Peer returns the other participant.
func (c ChatConversation) Peer(user shared.ID) shared.ID {
	if c.UserAID == user {
		return c.UserBID
	}
	if c.UserBID == user {
		return c.UserAID
	}
	return 0
}

// Participates reports whether user belongs to the conversation.
func (c ChatConversation) Participates(user shared.ID) bool {
	return user != 0 && (c.UserAID == user || c.UserBID == user)
}

// ChatParticipant stores each side's read cursor. Unread counts are derived
// from the cursor instead of a mutable counter so concurrent reads and sends
// stay consistent.
type ChatParticipant struct {
	Muted             bool       `json:"muted" gorm:"not null;default:false"`
	ConversationID    shared.ID  `json:"conversation_id,string" gorm:"primaryKey;autoIncrement:false"`
	UserID            shared.ID  `json:"user_id,string" gorm:"primaryKey;autoIncrement:false;index"`
	LastReadMessageID shared.ID  `json:"last_read_message_id,string,omitempty"`
	LastReadAt        *time.Time `json:"last_read_at,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
}

type ChatPreference struct {
	UserID         shared.ID `json:"-" gorm:"primaryKey;autoIncrement:false"`
	AllowStrangers bool      `json:"allow_strangers"`
}

type ChatBlock struct {
	BlockerID shared.ID `gorm:"primaryKey;autoIncrement:false"`
	BlockedID shared.ID `gorm:"primaryKey;autoIncrement:false;index"`
	CreatedAt time.Time
}

// ChatMessage is an immutable text message. ClientID is supplied by the
// client (for example a UUID from an IndexedDB outbox) and makes retries
// idempotent within one sender and conversation.
type ChatMessage struct {
	ID             shared.ID `json:"id,string" gorm:"primaryKey;autoIncrement:false"`
	ConversationID shared.ID `json:"conversation_id,string"`
	SenderID       shared.ID `json:"sender_id,string" gorm:"index"`
	ClientID       string    `json:"client_id,omitempty"`
	Kind           string    `json:"kind"`
	Body           string    `json:"body"`
	CreatedAt      time.Time `json:"created_at"`
}

// NormalizePair orders two account IDs so the same two users always map to
// the same conversation row.
func NormalizePair(first, second shared.ID) (shared.ID, shared.ID) {
	if first < second {
		return first, second
	}
	return second, first
}

// CleanBody trims surrounding whitespace and validates the message length.
func CleanBody(raw string) (string, error) {
	body := strings.TrimSpace(raw)
	n := utf8.RuneCountInString(body)
	if n < 1 || n > MaxBodyRunes {
		return "", shared.ErrInvalid
	}
	for _, r := range body {
		if r == 0 {
			return "", shared.ErrInvalid
		}
	}
	return body, nil
}

// CleanClientID validates an optional retry key.
func CleanClientID(raw string) (string, error) {
	id := strings.TrimSpace(raw)
	if id == "" {
		return "", nil
	}
	if !shared.ValidLength(id, 1, MaxClientID) {
		return "", shared.ErrInvalid
	}
	for _, r := range id {
		if r < 32 || r == 127 {
			return "", shared.ErrInvalid
		}
	}
	return id, nil
}

// Preview shortens a message for the conversation list.
func Preview(body string) string {
	runes := []rune(body)
	if len(runes) <= PreviewRunes {
		return body
	}
	return string(runes[:PreviewRunes-1]) + "…"
}
