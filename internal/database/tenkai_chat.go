package database

import "founders-toolkit-api/models"

// SaveTenkaiMessage persists one chat message in a project thread.
func (s *Service) SaveTenkaiMessage(msg *models.TenkaiMessage) error {
	return s.DB.Create(msg).Error
}

// GetTenkaiMessages returns the most recent `limit` messages for a thread,
// oldest-first. projectID nil = the user's General thread.
func (s *Service) GetTenkaiMessages(userID int64, projectID *int64, limit int) ([]models.TenkaiMessage, error) {
	var msgs []models.TenkaiMessage
	q := s.DB.Where("user_id = ?", userID)
	if projectID == nil {
		q = q.Where("project_id IS NULL")
	} else {
		q = q.Where("project_id = ?", *projectID)
	}
	if err := q.Order("created_at DESC").Limit(limit).Find(&msgs).Error; err != nil {
		return nil, err
	}
	// reverse to oldest-first
	for i, j := 0, len(msgs)-1; i < j; i, j = i+1, j-1 {
		msgs[i], msgs[j] = msgs[j], msgs[i]
	}
	return msgs, nil
}

// DeleteTenkaiMessages clears a thread.
func (s *Service) DeleteTenkaiMessages(userID int64, projectID *int64) error {
	q := s.DB.Where("user_id = ?", userID)
	if projectID == nil {
		q = q.Where("project_id IS NULL")
	} else {
		q = q.Where("project_id = ?", *projectID)
	}
	return q.Delete(&models.TenkaiMessage{}).Error
}

// TrimTenkaiMessages keeps only the most recent keepN messages in a thread.
func (s *Service) TrimTenkaiMessages(userID int64, projectID *int64, keepN int) error {
	var ids []int64
	q := s.DB.Model(&models.TenkaiMessage{}).Where("user_id = ?", userID)
	if projectID == nil {
		q = q.Where("project_id IS NULL")
	} else {
		q = q.Where("project_id = ?", *projectID)
	}
	if err := q.Order("created_at DESC").Limit(keepN).Pluck("id", &ids).Error; err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	del := s.DB.Where("user_id = ?", userID)
	if projectID == nil {
		del = del.Where("project_id IS NULL")
	} else {
		del = del.Where("project_id = ?", *projectID)
	}
	return del.Where("id NOT IN ?", ids).Delete(&models.TenkaiMessage{}).Error
}
