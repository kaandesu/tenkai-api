package models

import "time"

// MarketplaceTemplate is a one-click deployable app (n8n, Ghost, Postgres, …).
// It deploys directly from a pre-baked docker-compose, skipping the analysis agent.
type MarketplaceTemplate struct {
	ID          int64  `json:"id" gorm:"column:id;primaryKey"`
	Slug        string `json:"slug" gorm:"column:slug;not null;uniqueIndex"`
	Name        string `json:"name" gorm:"column:name;not null"`
	Description string `json:"description" gorm:"column:description"`
	Icon        string `json:"icon,omitempty" gorm:"column:icon"`
	LogoURL     string `json:"logo_url,omitempty" gorm:"column:logo_url"`
	Category    string `json:"category,omitempty" gorm:"column:category"`
	ComposeYAML string `json:"compose_yaml" gorm:"column:compose_yaml"`
	DefaultEnv  JSONB  `json:"default_env,omitempty" gorm:"column:default_env;type:jsonb"`
	// DeployCost is the per-template credit cost. 0 = fall back to billing.deploy_cost.
	DeployCost int       `json:"deploy_cost" gorm:"column:deploy_cost;default:0"`
	Enabled    bool      `json:"enabled" gorm:"column:enabled;default:true"`
	CreatedAt  time.Time `json:"created_at" gorm:"column:created_at;autoCreateTime"`
	UpdatedAt  time.Time `json:"updated_at" gorm:"column:updated_at;autoUpdateTime"`
}

func (MarketplaceTemplate) TableName() string { return "marketplace_templates" }
