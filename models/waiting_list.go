package models

import "time"

type WaitingListEntry struct {
	ID            int64     `json:"id"              gorm:"primaryKey;autoIncrement"`
	CompanyID     int64     `json:"company_id"      gorm:"not null"`
	LandingPageID *int64    `json:"landing_page_id"`
	UserID        int64     `json:"user_id"         gorm:"not null"`
	Email         string    `json:"email"           gorm:"not null"`
	Name          *string   `json:"name"`
	Message       *string   `json:"message"`
	SourceURL     *string   `json:"source_url"`
	CreatedAt     time.Time `json:"created_at"      gorm:"autoCreateTime"`
}

func (WaitingListEntry) TableName() string { return "waiting_list" }
