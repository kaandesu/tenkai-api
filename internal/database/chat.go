package database

import "founders-toolkit-api/models"

func (s *Service) SaveChatMessage(msg *models.ChatMessage) error {
	return s.DB.Create(msg).Error
}

func (s *Service) GetRecentChatMessages(userID, companyID int64, limit int) ([]models.ChatMessage, error) {
	var messages []models.ChatMessage
	err := s.DB.
		Where("user_id = ? AND company_id = ?", userID, companyID).
		Order("created_at DESC").
		Limit(limit).
		Find(&messages).Error
	if err != nil {
		return nil, err
	}
	// Reverse so oldest first
	for i, j := 0, len(messages)-1; i < j; i, j = i+1, j-1 {
		messages[i], messages[j] = messages[j], messages[i]
	}
	return messages, nil
}

func (s *Service) DeleteChatMessages(userID, companyID int64) error {
	return s.DB.
		Where("user_id = ? AND company_id = ?", userID, companyID).
		Delete(&models.ChatMessage{}).Error
}

func (s *Service) TrimChatMessages(userID, companyID int64, keepN int) error {
	// Delete all but the most recent keepN messages
	return s.DB.Exec(`
		DELETE FROM chat_messages
		WHERE user_id = ? AND company_id = ? AND id NOT IN (
			SELECT id FROM chat_messages
			WHERE user_id = ? AND company_id = ?
			ORDER BY created_at DESC
			LIMIT ?
		)`, userID, companyID, userID, companyID, keepN).Error
}
