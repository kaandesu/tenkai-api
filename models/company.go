package models

import "time"

type Company struct {
	ID             int64     `json:"id,omitempty" gorm:"column:id;primaryKey;autoIncrement"`
	UserID         int64     `json:"user_id,omitempty" gorm:"column:user_id;not null"`
	Name           string    `json:"name,omitempty" gorm:"column:name;not null"`
	Slug           string    `json:"slug,omitempty" gorm:"column:slug;uniqueIndex;not null"`
	Description    string    `json:"description,omitempty" gorm:"column:description"`
	LandingPageURL string    `json:"landing_page_url,omitempty" gorm:"column:landing_page_url"`
	Type           string    `json:"type,omitempty" gorm:"column:type"`
	LogoURL        string    `json:"logo_url,omitempty" gorm:"column:logo_url"`
	CreatedAt      time.Time `json:"created_at,omitempty" gorm:"column:created_at;autoCreateTime"`
	UpdatedAt      time.Time `json:"updated_at,omitempty" gorm:"column:updated_at;autoUpdateTime"`
}

func (Company) TableName() string { return "companies" }
