package models

import "time"

// Project is a Tenkai deployment target: a user's existing repo that the
// agent dockerizes and ships to Coolify. It reuses the slug-keyed build/deploy
// task queues (Slug == CompanySlug on those tasks) for the analyze→deploy flow.
type Project struct {
	ID                 int64  `json:"id" gorm:"column:id;primaryKey"`
	UserID             int64  `json:"user_id" gorm:"column:user_id;not null;index"`
	Slug               string `json:"slug" gorm:"column:slug;not null;uniqueIndex"`
	Name               string `json:"name" gorm:"column:name;not null"`
	Source             string `json:"source" gorm:"column:source;not null;default:github"` // github | zip | marketplace
	OriginURL          string `json:"origin_url,omitempty" gorm:"column:origin_url"`       // user's GitHub URL
	GiteaRepoURL       string `json:"gitea_repo_url,omitempty" gorm:"column:gitea_repo_url"`
	DefaultBranch      string `json:"default_branch,omitempty" gorm:"column:default_branch;default:main"`
	Stack              JSONB  `json:"stack,omitempty" gorm:"column:stack;type:jsonb"` // detected language/framework/services
	Status             string `json:"status" gorm:"column:status;default:importing"`  // importing|analyzing|needs_env|deploying|live|failed
	FQDN               string `json:"fqdn,omitempty" gorm:"column:fqdn"`
	CoolifyAppUUID     string `json:"coolify_app_uuid,omitempty" gorm:"column:coolify_app_uuid"`
	ServerUUID         string `json:"server_uuid,omitempty" gorm:"column:server_uuid"` // Coolify server the app runs on (server-pool prep)
	TemplateSlug       string `json:"template_slug,omitempty" gorm:"column:template_slug"`
	LastError          string `json:"last_error,omitempty" gorm:"column:last_error"`
	LastScaffoldCommit string `json:"last_scaffold_commit,omitempty" gorm:"column:last_scaffold_commit;default:''"`
	AnalyticsEnabled   bool   `json:"analytics_enabled" gorm:"column:analytics_enabled;default:false"`
	PosthogGroupKey    string `json:"posthog_group_key,omitempty" gorm:"column:posthog_group_key;default:''"`
	// Private-repo (GitHub App) fields. Zero/empty for public + marketplace projects.
	GithubInstallationID int64     `json:"github_installation_id,omitempty" gorm:"column:github_installation_id"`
	GithubRepoFullName   string    `json:"github_repo_full_name,omitempty" gorm:"column:github_repo_full_name"`
	GithubRepoID         int64     `json:"github_repo_id,omitempty" gorm:"column:github_repo_id"`
	IsPrivate            bool      `json:"is_private" gorm:"column:is_private;default:false"`
	// AutoSyncEnabled: when true, a push to DefaultBranch (via the GitHub App
	// webhook) triggers an agentless merge+redeploy. Opt-in, free, no agent run.
	AutoSyncEnabled bool `json:"auto_sync_enabled" gorm:"column:auto_sync_enabled;default:false"`
	CreatedAt            time.Time `json:"created_at" gorm:"column:created_at;autoCreateTime"`
	UpdatedAt            time.Time `json:"updated_at" gorm:"column:updated_at;autoUpdateTime"`
}

func (Project) TableName() string { return "projects" }
