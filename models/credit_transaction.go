package models

import "time"

// CreditTransaction is one entry in the signed credit ledger. Amount is negative
// for charges (deploy/redeploy) and positive for grants/purchases (signup, stripe).
type CreditTransaction struct {
	ID           int64     `json:"id" gorm:"column:id;primaryKey"`
	UserID       int64     `json:"user_id" gorm:"column:user_id;not null"`
	Amount       int64     `json:"amount" gorm:"column:amount;not null"`
	BalanceAfter int64     `json:"balance_after" gorm:"column:balance_after;not null"`
	Kind         string    `json:"kind" gorm:"column:kind;not null"` // signup|deploy|redeploy|topup|stripe|referral|admin|refund
	Reference    string    `json:"reference,omitempty" gorm:"column:reference"`
	ProjectID    *int64    `json:"project_id,omitempty" gorm:"column:project_id"`
	CreatedAt    time.Time `json:"created_at" gorm:"column:created_at;autoCreateTime"`
}

func (CreditTransaction) TableName() string { return "credit_transactions" }
