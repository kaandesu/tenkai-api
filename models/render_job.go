package models

import "time"

type RenderJob struct {
	ID          string     `json:"id"           gorm:"primaryKey"`
	ArtifactID  int64      `json:"artifact_id"  gorm:"not null"`
	CompanyID   int64      `json:"company_id"   gorm:"not null"`
	Status      string     `json:"status"       gorm:"not null;default:queued"`
	Spec        JSONB      `json:"spec"         gorm:"type:jsonb;default:'{}'"`
	WorkerID    *string    `json:"worker_id"    gorm:"column:worker_id"`
	ErrorMsg    *string    `json:"error_msg"    gorm:"column:error_msg"`
	RetryCount  int        `json:"retry_count"  gorm:"not null;default:0"`
	MaxRetries  int        `json:"max_retries"  gorm:"not null;default:3"`
	CreatedAt   time.Time  `json:"created_at"   gorm:"autoCreateTime"`
	ClaimedAt   *time.Time `json:"claimed_at"   gorm:"column:claimed_at"`
	CompletedAt *time.Time `json:"completed_at" gorm:"column:completed_at"`
	UpdatedAt   time.Time  `json:"updated_at"   gorm:"autoUpdateTime"`
}

func (RenderJob) TableName() string { return "render_jobs" }
