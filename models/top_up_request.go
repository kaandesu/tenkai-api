package models

import "time"

type TopUpRequest struct {
	ID        int64     `json:"id,omitempty" gorm:"column:id;primaryKey;autoIncrement"`
	UserID    int64     `json:"user_id,omitempty" gorm:"column:user_id;uniqueIndex;not null"`
	Amount    float64   `json:"amount,omitempty" gorm:"column:amount;not null"`
	CreatedAt time.Time `json:"created_at,omitempty" gorm:"column:created_at;autoCreateTime"`
	UpdatedAt time.Time `json:"updated_at,omitempty" gorm:"column:updated_at;autoUpdateTime"`
}

func (TopUpRequest) TableName() string { return "top_up_requests" }
