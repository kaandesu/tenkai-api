package database

import (
	"founders-toolkit-api/models"

	"gorm.io/gorm"
)

// ChargeCredits atomically deducts `amount` (a positive number) from the user's
// balance and records a negative ledger row. Returns ErrInsufficientCredits if
// the balance is too low. amount<=0 is a no-op success.
func (s *Service) ChargeCredits(userID int64, amount int, kind, reference string, projectID *int64) error {
	if amount <= 0 {
		return nil
	}
	return s.DB.Transaction(func(tx *gorm.DB) error {
		var newBalance int64
		res := tx.Raw(
			`UPDATE users SET credits = credits - ? WHERE id = ? AND credits >= ? RETURNING credits`,
			amount, userID, amount,
		).Scan(&newBalance)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrInsufficientCredits
		}
		return tx.Create(&models.CreditTransaction{
			UserID: userID, Amount: int64(-amount), BalanceAfter: newBalance,
			Kind: kind, Reference: reference, ProjectID: projectID,
		}).Error
	})
}

// AddCredits atomically adds `amount` to the user's balance and records a
// positive ledger row. For Stripe, the unique index on (reference where
// kind='stripe') makes this idempotent — a duplicate webhook is a no-op.
func (s *Service) AddCredits(userID int64, amount int, kind, reference string, projectID *int64) error {
	if amount <= 0 {
		return nil
	}
	return s.DB.Transaction(func(tx *gorm.DB) error {
		// Idempotency guard for stripe: skip if this session was already credited.
		if kind == "stripe" && reference != "" {
			var count int64
			if err := tx.Model(&models.CreditTransaction{}).
				Where("kind = 'stripe' AND reference = ?", reference).Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return nil
			}
		}
		var newBalance int64
		res := tx.Raw(
			`UPDATE users SET credits = credits + ? WHERE id = ? RETURNING credits`,
			amount, userID,
		).Scan(&newBalance)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return tx.Create(&models.CreditTransaction{
			UserID: userID, Amount: int64(amount), BalanceAfter: newBalance,
			Kind: kind, Reference: reference, ProjectID: projectID,
		}).Error
	})
}

// RecordLedger inserts a ledger row without changing the balance — used when the
// balance was already set elsewhere (e.g. starting credits granted at signup).
func (s *Service) RecordLedger(userID, amount, balanceAfter int64, kind, reference string) error {
	return s.DB.Create(&models.CreditTransaction{
		UserID: userID, Amount: amount, BalanceAfter: balanceAfter, Kind: kind, Reference: reference,
	}).Error
}

// GetCreditTransactions returns a user's ledger, newest-first.
func (s *Service) GetCreditTransactions(userID int64, limit, offset int) ([]models.CreditTransaction, error) {
	var txns []models.CreditTransaction
	err := s.DB.Where("user_id = ?", userID).
		Order("created_at DESC").Limit(limit).Offset(offset).Find(&txns).Error
	return txns, err
}
