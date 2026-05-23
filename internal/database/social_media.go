package database

import (
	"founders-toolkit-api/models"
	"time"
)

func (s *Service) CountSocialMediaPostsByCompany(companyID string, userID int64) (int64, error) {
	var count int64
	err := s.DB.Model(&models.SocialMediaPost{}).
		Where("company_id = ? AND user_id = ? AND status = 'completed'", companyID, userID).
		Count(&count).Error
	return count, err
}

func (s *Service) CreateSocialMediaPost(post *models.SocialMediaPost) error {
	return s.DB.Create(post).Error
}

func (s *Service) FinalizeSocialMediaPost(id int64, title, caption, imagePrompt, imageURL, imageBase64, status string) error {
	return s.DB.Model(&models.SocialMediaPost{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"title":        title,
			"caption":      caption,
			"image_prompt": imagePrompt,
			"image_url":    imageURL,
			"image_base64": imageBase64,
			"status":       status,
		}).Error
}

func (s *Service) GetSocialMediaPostsByPlatform(companyID string, userID int64, platform string) ([]models.SocialMediaPost, error) {
	var posts []models.SocialMediaPost
	err := s.DB.Where("company_id = ? AND user_id = ? AND platform = ? AND status != 'failed'", companyID, userID, platform).
		Order("created_at DESC").
		Find(&posts).Error
	return posts, err
}

func (s *Service) GetSocialMediaPostsByCompany(companyID string, userID int64) ([]models.SocialMediaPost, error) {
	var posts []models.SocialMediaPost
	err := s.DB.Where("company_id = ? AND user_id = ?", companyID, userID).
		Order("created_at DESC").
		Find(&posts).Error
	return posts, err
}

func (s *Service) GetSocialMediaPostByID(postID, companyID string, userID int64) (models.SocialMediaPost, error) {
	var post models.SocialMediaPost
	err := s.DB.Where("id = ? AND company_id = ? AND user_id = ?", postID, companyID, userID).First(&post).Error
	return post, err
}

func (s *Service) SetTweetID(postID int64, tweetID string, postedAt time.Time) error {
	return s.DB.Model(&models.SocialMediaPost{}).
		Where("id = ?", postID).
		Updates(map[string]any{
			"tweet_id":  tweetID,
			"posted_at": postedAt,
		}).Error
}

func (s *Service) CountTwitterPostsByCompany(companyID string, userID int64) (int64, error) {
	var count int64
	err := s.DB.Model(&models.SocialMediaPost{}).
		Where("company_id = ? AND user_id = ? AND platform = ?", companyID, userID, "twitter").
		Count(&count).Error
	return count, err
}

func (s *Service) GetTwitterPostsByCompany(companyID string, userID int64) ([]models.SocialMediaPost, error) {
	var posts []models.SocialMediaPost
	err := s.DB.Where("company_id = ? AND user_id = ? AND platform = ?", companyID, userID, "twitter").
		Order("created_at DESC").
		Find(&posts).Error
	return posts, err
}

func (s *Service) GetTwitterPostByID(postID, companyID string, userID int64) (models.SocialMediaPost, error) {
	var post models.SocialMediaPost
	err := s.DB.Where("id = ? AND company_id = ? AND user_id = ? AND platform = ?", postID, companyID, userID, "twitter").First(&post).Error
	return post, err
}

func (s *Service) GetSocialMediaPostsByUserID(userID int64) ([]models.SocialMediaPost, error) {
	var posts []models.SocialMediaPost
	err := s.DB.Where("user_id = ?", userID).Order("created_at DESC").Find(&posts).Error
	return posts, err
}
