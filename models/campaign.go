package models

import "time"

type Campaign struct {
	ID        int64     `json:"id"         gorm:"primaryKey;autoIncrement"`
	UserID    int64     `json:"user_id"    gorm:"not null"`
	CompanyID int64     `json:"company_id" gorm:"not null"`
	Name      string    `json:"name"       gorm:"not null;default:''"`
	Brief     string    `json:"brief"      gorm:"not null;default:''"`
	Voice     string    `json:"voice"      gorm:"not null;default:''"`
	Platforms JSONB     `json:"platforms"  gorm:"type:jsonb;default:'[]'"`
	Status    string    `json:"status"     gorm:"not null;default:draft"`
	// OneOff marks the invisible "stealth" campaign used to group ad-hoc one-off
	// posts. Hidden from the Campaigns list; at most one per company.
	OneOff bool `json:"one_off" gorm:"not null;default:false"`
	CreatedAt time.Time `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt time.Time `json:"updated_at" gorm:"autoUpdateTime"`
}

func (Campaign) TableName() string { return "campaigns" }
