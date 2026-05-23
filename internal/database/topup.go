package database

import (
	"founders-toolkit-api/models"
	"time"
)

func (s *Service) UpsertTopUpRequest(req *models.TopUpRequest) error {
	return s.DB.Exec(`
		INSERT INTO top_up_requests (user_id, amount, created_at, updated_at)
		VALUES (?, ?, NOW(), NOW())
		ON CONFLICT (user_id) DO UPDATE SET amount = EXCLUDED.amount, updated_at = NOW()
	`, req.UserID, req.Amount).Error
}

type TopUpRequestWithEmail struct {
	UserID    int64     `json:"user_id"`
	Email     string    `json:"email"`
	Amount    float64   `json:"amount"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (s *Service) GetAllTopUpRequests() ([]TopUpRequestWithEmail, error) {
	var results []TopUpRequestWithEmail
	err := s.DB.
		Model(&models.TopUpRequest{}).
		Select("top_up_requests.user_id, users.email, top_up_requests.amount, top_up_requests.updated_at").
		Joins("JOIN users ON users.id = top_up_requests.user_id").
		Order("top_up_requests.updated_at DESC").
		Scan(&results).Error
	return results, err
}
