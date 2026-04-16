package models

import "time"

type MarketplaceAgent struct {
	ID        string    `json:"id" gorm:"primaryKey;not null"`
	Available bool      `json:"available" gorm:"default:true"`
	Visible   bool      `json:"visible" gorm:"default:true"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
