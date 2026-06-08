package models

import "time"

// ProjectAddon is a managed resource (database, cache, object storage)
// provisioned in Coolify on the same server and wired into the project's env.
type ProjectAddon struct {
	ID                  int64     `json:"id" gorm:"column:id;primaryKey"`
	ProjectID           int64     `json:"project_id" gorm:"column:project_id;not null;index"`
	Type                string    `json:"type" gorm:"column:type;not null"` // postgres | redis | minio
	CoolifyResourceUUID string    `json:"coolify_resource_uuid,omitempty" gorm:"column:coolify_resource_uuid"`
	Status              string    `json:"status" gorm:"column:status;default:provisioning"` // provisioning | ready | failed | destroyed
	InjectedKeys        JSONB     `json:"injected_keys,omitempty" gorm:"column:injected_keys;type:jsonb"`
	CreatedAt           time.Time `json:"created_at" gorm:"column:created_at;autoCreateTime"`
	UpdatedAt           time.Time `json:"updated_at" gorm:"column:updated_at;autoUpdateTime"`
}

func (ProjectAddon) TableName() string { return "project_addons" }
