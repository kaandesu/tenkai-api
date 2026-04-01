package models

import "time"

type AgentAction struct {
	ID         int64     `json:"id"          gorm:"column:id;primaryKey;autoIncrement"`
	AgentID    int64     `json:"agent_id"    gorm:"column:agent_id;not null"`
	Operation  string    `json:"operation"   gorm:"column:operation;not null"`
	CreditCost int       `json:"credit_cost" gorm:"column:credit_cost;not null"`
	CreatedAt  time.Time `json:"created_at"  gorm:"column:created_at;autoCreateTime"`
}

func (AgentAction) TableName() string { return "agent_actions" }
