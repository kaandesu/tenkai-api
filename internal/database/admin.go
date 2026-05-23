package database

import "founders-toolkit-api/models"

func (s *Service) GetAllUsersPaginated(page, pageSize int, search string) ([]models.User, int64, error) {
	var users []models.User
	var total int64
	offset := (page - 1) * pageSize
	q := s.DB.Model(&models.User{})
	if search != "" {
		q = q.Where("email ILIKE ?", "%"+search+"%")
	}
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err := q.Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&users).Error
	return users, total, err
}

func (s *Service) GetAllCompaniesPaginated(page, pageSize int, search string) ([]models.Company, int64, error) {
	var companies []models.Company
	var total int64
	offset := (page - 1) * pageSize
	q := s.DB.Model(&models.Company{})
	if search != "" {
		q = q.Where("name ILIKE ?", "%"+search+"%")
	}
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err := q.Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&companies).Error
	return companies, total, err
}

func (s *Service) AdminUpdateUser(userID int64, updates map[string]any) (models.User, error) {
	var user models.User
	if err := s.DB.First(&user, userID).Error; err != nil {
		return user, err
	}
	err := s.DB.Model(&user).Updates(updates).Error
	return user, err
}

func (s *Service) AdminDeleteUser(userID int64) error {
	return s.DB.Delete(&models.User{}, userID).Error
}

func (s *Service) GetConfig(key string) (string, error) {
	var cfg models.AdminConfiguration
	err := s.DB.Where("key = ?", key).First(&cfg).Error
	if err != nil {
		return "", err
	}
	return cfg.Value, nil
}

func (s *Service) SetConfig(key string, value string) error {
	cfg := models.AdminConfiguration{Key: key, Value: value}
	return s.DB.Save(&cfg).Error
}

func (s *Service) GetAllConfig() ([]models.AdminConfiguration, error) {
	var configs []models.AdminConfiguration
	err := s.DB.Order("key ASC").Find(&configs).Error
	return configs, err
}

type AdminStats struct {
	TotalUsers                int64 `json:"total_users"`
	TotalCompanies            int64 `json:"total_companies"`
	TotalLandingPages         int64 `json:"total_landing_pages"`
	UniqueWaitlistEmails      int64 `json:"unique_waitlist_emails"`
	TotalCreditsInCirculation int64 `json:"total_credits_in_circulation"`
	PendingTopUpRequests      int64 `json:"pending_top_up_requests"`
}

func (s *Service) GetAdminStats() (AdminStats, error) {
	var stats AdminStats
	if err := s.DB.Model(&models.User{}).Count(&stats.TotalUsers).Error; err != nil {
		return stats, err
	}
	if err := s.DB.Model(&models.Company{}).Count(&stats.TotalCompanies).Error; err != nil {
		return stats, err
	}
	if err := s.DB.Model(&models.LandingPage{}).Where("status = 'completed'").Count(&stats.TotalLandingPages).Error; err != nil {
		return stats, err
	}
	if err := s.DB.Model(&models.WaitingListEntry{}).Distinct("email").Count(&stats.UniqueWaitlistEmails).Error; err != nil {
		return stats, err
	}
	if err := s.DB.Model(&models.User{}).Select("COALESCE(SUM(credits), 0)").Scan(&stats.TotalCreditsInCirculation).Error; err != nil {
		return stats, err
	}
	if err := s.DB.Model(&models.TopUpRequest{}).Count(&stats.PendingTopUpRequests).Error; err != nil {
		return stats, err
	}
	return stats, nil
}

type HearAboutCount struct {
	HearAbout string `json:"hear_about"`
	Count     int64  `json:"count"`
}

func (s *Service) GetHearAboutStats() ([]HearAboutCount, error) {
	var results []HearAboutCount
	err := s.DB.Model(&models.User{}).
		Select("hear_about, COUNT(*) as count").
		Where("hear_about IS NOT NULL AND hear_about != ''").
		Group("hear_about").
		Order("count DESC").
		Scan(&results).Error
	return results, err
}
