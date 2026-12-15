package infrastructure

import (
	"csu-teamup/internal/modules/chat/domain"
	"gorm.io/gorm"
)

func Migrate(tx *gorm.DB) error {
	return tx.AutoMigrate(&domain.ChatConversation{}, &domain.ChatParticipant{}, &domain.ChatMessage{})
}

func MigratePrivacy(tx *gorm.DB) error {
	return tx.AutoMigrate(&domain.ChatParticipant{}, &domain.ChatPreference{}, &domain.ChatBlock{})
}

func AddConstraints(tx *gorm.DB) error {
	for _, statement := range []string{
		"CREATE INDEX chat_message_feed ON chat_messages(conversation_id,id)",
		"CREATE UNIQUE INDEX chat_message_client ON chat_messages(conversation_id,sender_id,client_id) WHERE client_id<>''",
		"CREATE INDEX chat_conversation_activity ON chat_conversations(COALESCE(last_message_at,created_at) DESC,id DESC)",
		"CREATE INDEX chat_conversation_user_a ON chat_conversations(user_a_id)",
		"CREATE INDEX chat_conversation_user_b ON chat_conversations(user_b_id)",
		"ALTER TABLE chat_conversations ADD CONSTRAINT chat_conversation_pair_order CHECK (user_a_id<user_b_id)",
		"ALTER TABLE chat_messages ADD CONSTRAINT chat_message_body CHECK (char_length(body) BETWEEN 1 AND 2000)",
	} {
		if err := tx.Exec(statement).Error; err != nil {
			return err
		}
	}
	return nil
}

func AddForeignKeys(tx *gorm.DB) error {
	for _, statement := range []string{
		"ALTER TABLE chat_conversations ADD FOREIGN KEY (user_a_id) REFERENCES users(id)",
		"ALTER TABLE chat_conversations ADD FOREIGN KEY (user_b_id) REFERENCES users(id)",
		"ALTER TABLE chat_conversations ADD FOREIGN KEY (initiated_by) REFERENCES users(id)",
		"ALTER TABLE chat_participants ADD FOREIGN KEY (conversation_id) REFERENCES chat_conversations(id) ON DELETE CASCADE",
		"ALTER TABLE chat_participants ADD FOREIGN KEY (user_id) REFERENCES users(id)",
		"ALTER TABLE chat_messages ADD FOREIGN KEY (conversation_id) REFERENCES chat_conversations(id) ON DELETE CASCADE",
		"ALTER TABLE chat_messages ADD FOREIGN KEY (sender_id) REFERENCES users(id)",
	} {
		if err := tx.Exec(statement).Error; err != nil {
			return err
		}
	}
	return nil
}
