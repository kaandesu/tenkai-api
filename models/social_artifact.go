package models

import "time"

type SocialArtifact struct {
	ID         int64     `json:"id"          gorm:"primaryKey;autoIncrement"`
	UserID     int64     `json:"user_id"     gorm:"not null"`
	CompanyID  int64     `json:"company_id"  gorm:"not null"`
	CampaignID *int64    `json:"campaign_id" gorm:"column:campaign_id"`
	Platform   string    `json:"platform"    gorm:"not null"`
	Type       string    `json:"type"        gorm:"not null"`
	Caption    string    `json:"caption"     gorm:"not null;default:''"`
	PublicURL  string    `json:"public_url"  gorm:"not null;default:''"`
	ObjectKey  string    `json:"object_key"  gorm:"not null;default:''"`
	Meta       JSONB     `json:"meta"        gorm:"type:jsonb;default:'{}'"`
	Status      string     `json:"status"       gorm:"not null;default:queued"`
	PublishedAt *time.Time `json:"published_at" gorm:"column:published_at"`
	CreatedAt   time.Time  `json:"created_at"   gorm:"autoCreateTime"`
	UpdatedAt   time.Time  `json:"updated_at"   gorm:"autoUpdateTime"`
}

func (SocialArtifact) TableName() string { return "social_artifacts" }
