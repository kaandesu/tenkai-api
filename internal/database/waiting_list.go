package database

import "founders-toolkit-api/models"

func (s *Service) CountWaitingListByCompany(companyID string, userID int64) (int64, error) {
	var count int64
	err := s.DB.Model(&models.WaitingListEntry{}).
		Where("company_id = ? AND user_id = ?", companyID, userID).
		Count(&count).Error
	return count, err
}

func (s *Service) CreateWaitingListEntry(entry *models.WaitingListEntry) error {
	return s.DB.Create(entry).Error
}

func (s *Service) GetWaitingListByCompany(companyID string, userID int64) ([]models.WaitingListEntry, error) {
	var entries []models.WaitingListEntry
	err := s.DB.Where("company_id = ? AND user_id = ?", companyID, userID).
		Order("created_at DESC").
		Find(&entries).Error
	return entries, err
}

func (s *Service) CreateKampaiWaitingListEntry(entry *models.KampaiWaitingListEntry) error {
	return s.DB.Create(entry).Error
}

func (s *Service) GetKampaiWaitingList() ([]models.KampaiWaitingListEntry, error) {
	var entries []models.KampaiWaitingListEntry
	err := s.DB.Select("*").
		Order("created_at DESC").
		Find(&entries).Error
	return entries, err
}

func (s *Service) GetWaitingListCountByUserID(userID int64) (int64, error) {
	var count int64
	err := s.DB.Model(&models.WaitingListEntry{}).Where("user_id = ?", userID).Count(&count).Error
	return count, err
}

func (s *Service) GetUniqueWaitingListEmailCount() (int64, error) {
	var count int64
	err := s.DB.Model(&models.WaitingListEntry{}).Distinct("email").Count(&count).Error
	return count, err
}
