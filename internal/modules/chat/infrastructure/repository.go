package infrastructure

import (
	"errors"
	"slices"

	"csu-teamup/internal/modules/chat/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

// ConversationRow joins a conversation with both participants' read cursors.
type ConversationRow struct {
	domain.ChatConversation
	Muted        bool
	MyLastRead   shared.ID `gorm:"column:my_last_read"`
	PeerLastRead shared.ID `gorm:"column:peer_last_read"`
}

// ListConversations returns conversations for one participant ordered by the
// latest activity. A conversation always has exactly two participants.
func ListConversations(db *gorm.DB, user shared.ID, limit, offset int) ([]ConversationRow, error) {
	var rows []ConversationRow
	err := db.Raw(`
		SELECT c.*, mine.muted, mine.last_read_message_id AS my_last_read, peer.last_read_message_id AS peer_last_read
		FROM chat_conversations c
		JOIN chat_participants mine ON mine.conversation_id = c.id AND mine.user_id = ?
		JOIN chat_participants peer ON peer.conversation_id = c.id AND peer.user_id <> ?
		ORDER BY COALESCE(c.last_message_at, c.created_at) DESC, c.id DESC
		LIMIT ? OFFSET ?`, user, user, limit, offset).Scan(&rows).Error
	return rows, err
}

// ConversationFor returns a conversation only when user participates in it.
func ConversationFor(db *gorm.DB, user, id shared.ID) (domain.ChatConversation, error) {
	var c domain.ChatConversation
	if err := db.Raw(`
		SELECT c.* FROM chat_conversations c
		JOIN chat_participants p ON p.conversation_id = c.id AND p.user_id = ?
		WHERE c.id = ?`, user, id).Scan(&c).Error; err != nil {
		return c, err
	}
	if c.ID == 0 {
		return c, shared.ErrMissing
	}
	return c, nil
}

// Participant loads one side's read state.
func Participant(db *gorm.DB, conversation, user shared.ID) (domain.ChatParticipant, error) {
	var p domain.ChatParticipant
	err := db.Take(&p, "conversation_id = ? AND user_id = ?", conversation, user).Error
	return p, storage.Missing(err)
}

// Messages returns a page in ascending order. When after is set the page moves
// forward; otherwise it moves backward from before (or from the newest
// message when before is zero). The boolean reports whether another page
// exists in the same direction.
func Messages(db *gorm.DB, conversation, before, after shared.ID, limit int) ([]domain.ChatMessage, bool, error) {
	q := db.Where("conversation_id = ?", conversation)
	forward := after != 0
	if forward {
		q = q.Where("id > ?", after)
	}
	if before != 0 {
		q = q.Where("id < ?", before)
	}
	order := "id DESC"
	if forward {
		order = "id ASC"
	}
	var rows []domain.ChatMessage
	if err := q.Order(order).Limit(limit + 1).Find(&rows).Error; err != nil {
		return nil, false, err
	}
	more := len(rows) > limit
	if more {
		rows = rows[:limit]
	}
	if !forward {
		slices.Reverse(rows)
	}
	return rows, more, nil
}

// LatestMessageID returns the newest message ID, or zero for an empty
// conversation.
func LatestMessageID(db *gorm.DB, conversation shared.ID) (shared.ID, error) {
	var message domain.ChatMessage
	err := db.Select("id").Where("conversation_id = ?", conversation).Order("id DESC").Take(&message).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, nil
	}
	return message.ID, err
}

// MessageFor returns one message inside a conversation.
func MessageFor(db *gorm.DB, conversation, id shared.ID) (domain.ChatMessage, error) {
	var message domain.ChatMessage
	err := db.Take(&message, "conversation_id = ? AND id = ?", conversation, id).Error
	return message, storage.Missing(err)
}

// UnreadCounts groups unread messages by conversation for the given page.
func UnreadCounts(db *gorm.DB, user shared.ID, conversations []shared.ID) (map[shared.ID]int64, error) {
	counts := make(map[shared.ID]int64, len(conversations))
	if len(conversations) == 0 {
		return counts, nil
	}
	var rows []struct {
		ConversationID shared.ID `gorm:"column:conversation_id"`
		Total          int64     `gorm:"column:total"`
	}
	err := db.Table("chat_messages AS m").
		Select("m.conversation_id, COUNT(*) AS total").
		Joins("JOIN chat_participants AS p ON p.conversation_id = m.conversation_id AND p.user_id = ?", user).
		Where("m.conversation_id IN ? AND m.sender_id <> ? AND m.id > p.last_read_message_id", conversations, user).
		Group("m.conversation_id").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		counts[row.ConversationID] = row.Total
	}
	return counts, nil
}

// Unread returns the total unread messages and the number of unread
// conversations for the navigation badge.
func Unread(db *gorm.DB, user shared.ID) (int64, int64, error) {
	var row struct {
		Messages      int64 `gorm:"column:messages"`
		Conversations int64 `gorm:"column:conversations"`
	}
	err := db.Raw(`
		SELECT COUNT(*) AS messages, COUNT(DISTINCT m.conversation_id) AS conversations
		FROM chat_messages m
		JOIN chat_participants p ON p.conversation_id = m.conversation_id AND p.user_id = ?
		WHERE NOT p.muted AND m.sender_id <> ? AND m.id > p.last_read_message_id`, user, user).Scan(&row).Error
	return row.Messages, row.Conversations, err
}

// Blocked is symmetric. Call from the same transaction as an invitation or nudge.
func Blocked(tx *gorm.DB, a, b shared.ID) (bool, error) {
	var blocked bool
	err := tx.Raw("SELECT EXISTS(SELECT 1 FROM chat_blocks WHERE (blocker_id,blocked_id) IN ((?,?),(?,?)))", a, b, b, a).Scan(&blocked).Error
	return blocked, err
}
