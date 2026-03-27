package models

import "time"

type LandingPage struct {
	ID          int64      `json:"id"           gorm:"primaryKey;autoIncrement"`
	UserID      int64      `json:"user_id"      gorm:"not null"`
	CompanyID   int64      `json:"company_id"   gorm:"not null"`
	HTML        string     `json:"html"         gorm:"not null"`
	Status      string     `json:"status"       gorm:"not null;default:completed"`
	Published   bool       `json:"published"    gorm:"not null;default:false"`
	Slug        string     `json:"slug"         gorm:"not null;uniqueIndex"`
	PublishedAt *time.Time `json:"published_at"`
	CreatedAt   time.Time  `json:"created_at"   gorm:"autoCreateTime"`
}

func (LandingPage) TableName() string { return "landing_pages" }

type LandingPageEntry struct {
	ID          int64      `json:"id"`
	CreatedAt   time.Time  `json:"created_at"`
	HTML        string     `json:"html"`
	Status      string     `json:"status"`
	Published   bool       `json:"published"`
	Slug        string     `json:"slug"`
	PublishedAt *time.Time `json:"published_at"`
}
