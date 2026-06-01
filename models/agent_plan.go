package models

import "time"

type AgentPlan struct {
	ID          int64     `json:"id"           gorm:"primaryKey;autoIncrement"`
	UserID      int64     `json:"user_id"      gorm:"not null"`
	CompanyID   int64     `json:"company_id"   gorm:"not null"`
	Type        string    `json:"type"         gorm:"not null;default:'landing_page'"`
	Plan        string    `json:"plan"         gorm:"not null"`
	ContextHash string    `json:"context_hash" gorm:"column:context_hash"`
	CreatedAt   time.Time `json:"created_at"   gorm:"autoCreateTime"`
	UpdatedAt   time.Time `json:"updated_at"   gorm:"autoUpdateTime"`
}

func (AgentPlan) TableName() string { return "agent_plans" }
