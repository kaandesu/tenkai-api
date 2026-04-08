package models

import "time"

type ChatMessage struct {
	ID        int64     `json:"id"         gorm:"primaryKey;autoIncrement"`
	UserID    int64     `json:"user_id"    gorm:"not null"`
	CompanyID int64     `json:"company_id" gorm:"not null"`
	Role      string    `json:"role"       gorm:"not null"`
	Content   string    `json:"content"    gorm:"not null"`
	CreatedAt time.Time `json:"created_at" gorm:"autoCreateTime"`
}

func (ChatMessage) TableName() string { return "chat_messages" }
