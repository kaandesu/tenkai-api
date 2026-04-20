package models

import "time"

type Referral struct {
	ID        string    `json:"id"         gorm:"column:id;primaryKey"`
	UserID    int64     `json:"user_id"    gorm:"column:user_id;not null;uniqueIndex"`
	UsesCount int       `json:"uses_count" gorm:"column:uses_count;default:0"`
	CreatedAt time.Time `json:"created_at" gorm:"column:created_at;autoCreateTime"`
	UpdatedAt time.Time `json:"updated_at" gorm:"column:updated_at;autoUpdateTime"`
}

func (Referral) TableName() string { return "referrals" }
