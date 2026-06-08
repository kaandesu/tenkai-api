package models

import "time"

type DeployTask struct {
	ID          string     `json:"id" gorm:"column:id;primaryKey"`
	CompanyID   int64      `json:"company_id" gorm:"column:company_id;not null"`
	CompanySlug string     `json:"company_slug" gorm:"column:company_slug;not null"`
	ProjectID   *int64     `json:"project_id,omitempty" gorm:"column:project_id"`
	Status      string     `json:"status" gorm:"column:status;default:queued"`
	WorkerID    string     `json:"worker_id,omitempty" gorm:"column:worker_id"`
	ErrorMsg    string     `json:"error_msg,omitempty" gorm:"column:error_msg"`
	RetryCount  int        `json:"retry_count" gorm:"column:retry_count;default:0"`
	MaxRetries  int        `json:"max_retries" gorm:"column:max_retries;default:3"`
	CreatedAt   time.Time  `json:"created_at" gorm:"column:created_at;autoCreateTime"`
	ClaimedAt   *time.Time `json:"claimed_at,omitempty" gorm:"column:claimed_at"`
	CompletedAt *time.Time `json:"completed_at,omitempty" gorm:"column:completed_at"`
	UpdatedAt   time.Time  `json:"updated_at" gorm:"column:updated_at;autoUpdateTime"`
}

func (DeployTask) TableName() string { return "deploy_tasks" }
