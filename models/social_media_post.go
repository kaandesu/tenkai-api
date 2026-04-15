package models

import "time"

type SocialMediaPost struct {
	ID          int64      `json:"id"           gorm:"primaryKey;autoIncrement"`
	UserID      int64      `json:"user_id"      gorm:"not null"`
	CompanyID   int64      `json:"company_id"   gorm:"not null"`
	Platform    string     `json:"platform"     gorm:"not null;default:linkedin"`
	Title       string     `json:"title"        gorm:"not null"`
	Caption     string     `json:"caption"      gorm:"not null"`
	ImagePrompt string     `json:"image_prompt" gorm:"not null"`
	ImageURL    string     `json:"image_url"    gorm:"not null"`
	ImageBase64 string     `json:"image_base64" gorm:"not null"`
	TweetID     string     `json:"tweet_id"     gorm:"column:tweet_id"`
	PostedAt    *time.Time `json:"posted_at"    gorm:"column:posted_at"`
	Status      string     `json:"status"       gorm:"not null;default:completed"`
	CreatedAt   time.Time  `json:"created_at"   gorm:"autoCreateTime"`
}

func (SocialMediaPost) TableName() string { return "social_media_posts" }
