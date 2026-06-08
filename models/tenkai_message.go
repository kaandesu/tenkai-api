package models

import "time"

// TenkaiMessage is one message in a project-scoped agent conversation.
// ProjectID is nil for the user's General (project-less) thread.
type TenkaiMessage struct {
	ID        int64     `json:"id" gorm:"column:id;primaryKey"`
	UserID    int64     `json:"user_id" gorm:"column:user_id;not null"`
	ProjectID *int64    `json:"project_id,omitempty" gorm:"column:project_id"`
	Role      string    `json:"role" gorm:"column:role;not null"`
	Content   string    `json:"content" gorm:"column:content;not null"`
	CreatedAt time.Time `json:"created_at" gorm:"column:created_at;autoCreateTime"`
}

func (TenkaiMessage) TableName() string { return "tenkai_messages" }
