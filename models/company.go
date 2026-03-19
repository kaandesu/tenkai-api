package models

import "time"

type Company struct {
	ID             int64     `json:"id,omitempty" gorm:"column:id;primaryKey;autoIncrement"`
	UserID         int64     `json:"user_id,omitempty" gorm:"column:user_id;not null"`
	Name           string    `json:"name,omitempty" gorm:"column:name;not null"`
	Description    string    `json:"description,omitempty" gorm:"column:description"`
	LandingPageURL string    `json:"landing_page_url,omitempty" gorm:"column:landing_page_url"`
	Type           string    `json:"type,omitempty" gorm:"column:type"`
	LogoURL        string    `json:"logo_url,omitempty" gorm:"column:logo_url"`
	CreatedAt      time.Time `json:"created_at,omitempty" gorm:"column:created_at;autoCreateTime"`
	UpdatedAt      time.Time `json:"updated_at,omitempty" gorm:"column:updated_at;autoUpdateTime"`
}

func (Company) TableName() string { return "companies" }

type CompanyAgent struct {
	ID        int64     `json:"id,omitempty" gorm:"column:id;primaryKey;autoIncrement"`
	UserID    int64     `json:"user_id,omitempty" gorm:"column:user_id;not null"`
	CompanyID int64     `json:"company_id,omitempty" gorm:"column:company_id;not null"`
	AgentID   int64     `json:"agent_id,omitempty" gorm:"column:agent_id;not null"`
	CreatedAt time.Time `json:"created_at,omitempty" gorm:"column:created_at;autoCreateTime"`
}

func (CompanyAgent) TableName() string { return "company_agents" }
