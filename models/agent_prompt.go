package models

import "time"

type AgentPrompt struct {
	ID        int64     `json:"id"         gorm:"primaryKey;autoIncrement"`
	Type      string    `json:"type"       gorm:"not null;index"`
	Prompt    string    `json:"prompt"     gorm:"not null"`
	Version   int       `json:"version"    gorm:"not null;default:1"`
	CreatedAt time.Time `json:"created_at" gorm:"autoCreateTime"`
}

func (AgentPrompt) TableName() string { return "agent_prompts" }
