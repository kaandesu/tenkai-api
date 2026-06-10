package models

import "time"

// GithubInstallation records a GitHub App installation a user has connected.
// One user may have several (their personal account + orgs).
type GithubInstallation struct {
	ID             int64     `json:"id" gorm:"column:id;primaryKey;autoIncrement"`
	UserID         int64     `json:"user_id" gorm:"column:user_id;not null;index"`
	InstallationID int64     `json:"installation_id" gorm:"column:installation_id;not null;uniqueIndex"`
	AccountLogin   string    `json:"account_login" gorm:"column:account_login;not null"`
	AccountType    string    `json:"account_type" gorm:"column:account_type;not null"` // User | Organization
	CreatedAt      time.Time `json:"created_at" gorm:"column:created_at;autoCreateTime"`
	UpdatedAt      time.Time `json:"updated_at" gorm:"column:updated_at;autoUpdateTime"`
}

func (GithubInstallation) TableName() string { return "github_installations" }
