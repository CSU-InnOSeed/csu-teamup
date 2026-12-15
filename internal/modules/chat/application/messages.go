package application

import (
	"context"
	"errors"
	"time"

	"csu-teamup/internal/modules/chat/domain"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Send appends a message and advances the sender's read cursor. client_id is
// optional and makes retries idempotent for a sender inside one conversation.
func (s *Service) Send(ctx context.Context, user, id shared.ID, in SendInput) (domain.ChatMessage, error) {
	if user == 0 || id == 0 {
		return domain.ChatMessage{}, shared.ErrMissing
	}
	body, err := domain.CleanBody(in.Body)
	if err != nil {
		return domain.ChatMessage{}, err
	}
	clientID, err := domain.CleanClientID(in.ClientID)
	if err != nil {
		return domain.ChatMessage{}, err
	}
	if err := s.limit(ctx, "chat-send:"+shared.Number(user), time.Minute, 60); err != nil {
		return domain.ChatMessage{}, err
	}
	var message domain.ChatMessage
	var recipients []shared.ID
	created := false
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(storage.TeamWriteLock).Error; err != nil {
			return err
		}
		var c domain.ChatConversation
		if err := storage.Lock(tx, &c, id); err != nil {
			return err
		}
		if !c.Participates(user) {
			return shared.ErrMissing
		}
		if err := s.Account.RequireActive(tx, user); err != nil {
			return err
		}
		var p domain.ChatParticipant
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&p, "conversation_id = ? AND user_id = ?", id, user).Error; err != nil {
			return storage.Missing(err)
		}
		recipients = []shared.ID{user, c.Peer(user)}
		if clientID != "" {
			err := tx.Take(&message, "conversation_id = ? AND sender_id = ? AND client_id = ?", id, user, clientID).Error
			if err == nil {
				return nil
			}
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}
		if err := requireContact(tx, user, c.Peer(user), c.RecruitmentID); err != nil {
			return err
		}
		now := shared.Now()
		next := domain.ChatMessage{ID: s.ID(), ConversationID: id, SenderID: user, ClientID: clientID,
			Kind: domain.KindText, Body: body, CreatedAt: now}
		write := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&next)
		if write.Error != nil {
			return write.Error
		}
		if write.RowsAffected == 0 {
			// Another request with the same client_id won the race. A conflict
			// without a client_id can only be a duplicate primary key.
			if clientID == "" {
				return shared.ErrState
			}
			return tx.Take(&message, "conversation_id = ? AND sender_id = ? AND client_id = ?", id, user, clientID).Error
		}
		message = next
		created = true
		if err := tx.Model(&domain.ChatConversation{}).Where("id = ?", id).Updates(map[string]any{
			"last_message_id": message.ID, "last_message_preview": domain.Preview(body), "last_message_at": now,
		}).Error; err != nil {
			return err
		}
		if s.Notifications != nil {
			if err := s.Notifications.ChatMail(tx, c.Peer(user), id, c.RecruitmentID, message.ID); err != nil {
				return err
			}
		}
		if err := tx.Model(&domain.ChatParticipant{}).Where("conversation_id = ? AND user_id = ?", id, user).
			Updates(map[string]any{"last_read_message_id": message.ID, "last_read_at": now}).Error; err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return domain.ChatMessage{}, err
	}
	if created && s.Realtime != nil {
		s.Realtime.MessageCreated(recipients, message)
	}
	return message, nil
}

func (s *Service) limit(ctx context.Context, key string, window time.Duration, count int) error {
	// Rate limiting is an extra protection; a service assembled without Redis
	// (for example the bootstrap-admin command) still works without it.
	if s.Limit == nil || s.Redis == nil {
		return nil
	}
	return s.Limit(ctx, key, window, count)
}
