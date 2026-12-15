package application

import (
	"csu-teamup/internal/modules/chat/domain"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
)

// EraseUserData removes all conversations involving a deleted account,
// including their messages and read cursors.
func (s *Service) EraseUserData(tx *gorm.DB, user shared.ID) error {
	if err := tx.Where("user_id=?", user).Delete(&domain.ChatPreference{}).Error; err != nil {
		return err
	}
	if err := tx.Where("blocker_id=? OR blocked_id=?", user, user).Delete(&domain.ChatBlock{}).Error; err != nil {
		return err
	}
	var ids []shared.ID
	if err := tx.Model(&domain.ChatConversation{}).Where("user_a_id = ? OR user_b_id = ?", user, user).Pluck("id", &ids).Error; err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	if err := tx.Where("conversation_id IN ?", ids).Delete(&domain.ChatMessage{}).Error; err != nil {
		return err
	}
	if err := tx.Where("conversation_id IN ?", ids).Delete(&domain.ChatParticipant{}).Error; err != nil {
		return err
	}
	return tx.Where("id IN ?", ids).Delete(&domain.ChatConversation{}).Error
}
