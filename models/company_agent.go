package models

import "time"

type CompanyAgent struct {
	ID          int64     `json:"id,omitempty"          gorm:"column:id;primaryKey;autoIncrement"`
	UserID      int64     `json:"user_id,omitempty"     gorm:"column:user_id;not null"`
	CompanyID   int64     `json:"company_id,omitempty"  gorm:"column:company_id;not null"`
	Title       string    `json:"title,omitempty"       gorm:"column:title;not null"`
	Name        string    `json:"name,omitempty"        gorm:"column:name;not null"`
	Description string    `json:"description,omitempty" gorm:"column:description"`
	Status      string    `json:"status,omitempty"      gorm:"column:status;not null"`
	AvatarURL   string    `json:"avatar_url,omitempty"  gorm:"column:avatar_url"`
	Meta        JSONB     `json:"meta,omitempty"        gorm:"column:meta;type:jsonb"`
	CreatedAt   time.Time `json:"created_at,omitempty"  gorm:"column:created_at;autoCreateTime"`
	UpdatedAt   time.Time `json:"updated_at,omitempty"  gorm:"column:updated_at;autoUpdateTime"`
}

func (CompanyAgent) TableName() string { return "company_agents" }

type AgentTask struct {
	ID          int64     `json:"id,omitempty"          gorm:"column:id;primaryKey;autoIncrement"`
	AgentID     int64     `json:"agent_id,omitempty"    gorm:"column:agent_id;not null"`
	UserID      int64     `json:"user_id,omitempty"     gorm:"column:user_id;not null"`
	Title       string    `json:"title,omitempty"       gorm:"column:title;not null"`
	Description string    `json:"description,omitempty" gorm:"column:description"`
	Status      string    `json:"status,omitempty"      gorm:"column:status;not null"`
	Meta        JSONB     `json:"meta,omitempty"        gorm:"column:meta;type:jsonb"`
	CreatedAt   time.Time `json:"created_at,omitempty"  gorm:"column:created_at;autoCreateTime"`
	UpdatedAt   time.Time `json:"updated_at,omitempty"  gorm:"column:updated_at;autoUpdateTime"`
}

func (AgentTask) TableName() string { return "agent_tasks" }
