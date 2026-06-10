package database

import (
	"founders-toolkit-api/models"

	"gorm.io/gorm/clause"
)

// ---- GitHub App installations ----

// UpsertGithubInstallation inserts or refreshes an installation by its unique
// GitHub installation_id, re-binding it to the connecting user.
func (s *Service) UpsertGithubInstallation(g *models.GithubInstallation) error {
	return s.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "installation_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"user_id", "account_login", "account_type", "updated_at"}),
	}).Create(g).Error
}

func (s *Service) ListGithubInstallationsByUser(userID int64) ([]models.GithubInstallation, error) {
	var gs []models.GithubInstallation
	err := s.DB.Where("user_id = ?", userID).Order("created_at DESC").Find(&gs).Error
	return gs, err
}

// GetGithubInstallationForUser loads an installation only if it belongs to the
// given user, so callers can authorize access to it.
func (s *Service) GetGithubInstallationForUser(userID, installationID int64) (models.GithubInstallation, error) {
	var g models.GithubInstallation
	err := s.DB.Where("installation_id = ? AND user_id = ?", installationID, userID).First(&g).Error
	return g, err
}
