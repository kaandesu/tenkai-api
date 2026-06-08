package models

import "time"

// ProjectEnv is one environment variable for a project. Value is stored
// encrypted-at-rest (crypto.Encrypt, "enc:" prefix) and synced to Coolify as
// the runtime source. Required=true rows are keys the agent discovered the app
// needs but the user has not filled in yet.
type ProjectEnv struct {
	ID        int64     `json:"id" gorm:"column:id;primaryKey"`
	ProjectID int64     `json:"project_id" gorm:"column:project_id;not null;index:idx_project_env,unique,priority:1"`
	Key       string    `json:"key" gorm:"column:key;not null;index:idx_project_env,unique,priority:2"`
	Value     string    `json:"-" gorm:"column:value_encrypted"` // ciphertext; never serialized raw
	IsSecret  bool      `json:"is_secret" gorm:"column:is_secret;default:true"`
	Source    string    `json:"source" gorm:"column:source;default:user"` // user | agent | addon
	Required  bool      `json:"required" gorm:"column:required;default:false"`
	CreatedAt time.Time `json:"created_at" gorm:"column:created_at;autoCreateTime"`
	UpdatedAt time.Time `json:"updated_at" gorm:"column:updated_at;autoUpdateTime"`
}

func (ProjectEnv) TableName() string { return "project_envs" }
