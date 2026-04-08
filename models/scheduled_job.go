package models

import "time"

type ScheduledJob struct {
	ID         int64      `json:"id"              gorm:"column:id;primaryKey;autoIncrement"`
	UserID     int64      `json:"user_id"          gorm:"column:user_id;not null"`
	CompanyID  int64      `json:"company_id"       gorm:"column:company_id;not null"`
	AgentName  string     `json:"agent_name"       gorm:"column:agent_name;not null"`
	Status     string     `json:"status"           gorm:"column:status;not null;default:active"`
	RunsPerDay int        `json:"runs_per_day"     gorm:"column:runs_per_day;not null;default:1"`
	NextRunAt  time.Time  `json:"next_run_at"      gorm:"column:next_run_at;not null"`
	LastRunAt  *time.Time `json:"last_run_at"      gorm:"column:last_run_at"`
	LastStatus *string    `json:"last_status"      gorm:"column:last_status"`
	Meta       JSONB      `json:"meta,omitempty"   gorm:"column:meta;type:jsonb"`
	CreatedAt  time.Time  `json:"created_at"       gorm:"column:created_at;autoCreateTime"`
	UpdatedAt  time.Time  `json:"updated_at"       gorm:"column:updated_at;autoUpdateTime"`
}

func (ScheduledJob) TableName() string { return "scheduled_jobs" }
