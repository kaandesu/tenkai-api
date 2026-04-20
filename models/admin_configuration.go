package models

import "time"

type AdminConfiguration struct {
	Key         string    `json:"key"         gorm:"column:key;primaryKey"`
	Value       string    `json:"value"       gorm:"column:value;not null"`
	Description string    `json:"description" gorm:"column:description"`
	CreatedAt   time.Time `json:"created_at"  gorm:"column:created_at;autoCreateTime"`
	UpdatedAt   time.Time `json:"updated_at"  gorm:"column:updated_at;autoUpdateTime"`
}

func (AdminConfiguration) TableName() string { return "admin_configuration" }
