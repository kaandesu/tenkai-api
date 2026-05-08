package models

import "time"

type CompanyNextFeature struct {
	ID        int64       `json:"id,omitempty" gorm:"column:id;primaryKey;autoIncrement"`
	CompanyID int64       `json:"company_id,omitempty" gorm:"column:company_id;not null"`
	UserID    int64       `json:"user_id,omitempty" gorm:"column:user_id;not null"`
	Features  StringArray `json:"features" gorm:"column:features;type:text[]"`
	Other     *string     `json:"other,omitempty" gorm:"column:other"`
	CreatedAt time.Time   `json:"created_at,omitempty" gorm:"column:created_at;autoCreateTime"`
}

func (CompanyNextFeature) TableName() string { return "company_next_features" }
