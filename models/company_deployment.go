package models

import "time"

type CompanyDeployment struct {
	ID                 string `json:"id" gorm:"column:id;primaryKey"`
	CompanyID          int64  `json:"company_id" gorm:"column:company_id;not null"`
	CompanySlug        string `json:"company_slug" gorm:"column:company_slug;not null;uniqueIndex"`
	CoolifyAppUUID     string `json:"coolify_app_uuid" gorm:"column:coolify_app_uuid;not null"`
	CoolifyProjectUUID string `json:"coolify_project_uuid,omitempty" gorm:"column:coolify_project_uuid"`
	ServerUUID         string `json:"server_uuid,omitempty" gorm:"column:server_uuid"`
	RepoURL            string `json:"repo_url" gorm:"column:repo_url;not null"`
	Branch             string `json:"branch" gorm:"column:branch;default:main"`
	FQDN               string `json:"fqdn" gorm:"column:fqdn;not null"`

	Status    string    `json:"status" gorm:"column:status;default:creating_resource"`
	CreatedAt time.Time `json:"created_at" gorm:"column:created_at;autoCreateTime"`
	UpdatedAt time.Time `json:"updated_at" gorm:"column:updated_at;autoUpdateTime"`
}

func (CompanyDeployment) TableName() string { return "company_deployments" }
