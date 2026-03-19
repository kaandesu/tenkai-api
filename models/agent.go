package models

import "time"

type Agent struct {
	ID            int64     `json:"id,omitempty" gorm:"column:id;primaryKey;autoIncrement"`
	UserID        int64     `json:"user_id,omitempty" gorm:"column:user_id;not null"`
	Name          string    `json:"name,omitempty" gorm:"column:name;not null"`
	Description   string    `json:"description,omitempty" gorm:"column:description"`
	Role          string    `json:"role,omitempty" gorm:"column:role"`
	Settings      JSONB     `json:"settings,omitempty" gorm:"column:settings;type:jsonb"`
	Configuration JSONB     `json:"configuration,omitempty" gorm:"column:configuration;type:jsonb"`
	CreatedAt     time.Time `json:"created_at,omitempty" gorm:"column:created_at;autoCreateTime"`
	UpdatedAt     time.Time `json:"updated_at,omitempty" gorm:"column:updated_at;autoUpdateTime"`
}

func (Agent) TableName() string { return "agents" }
