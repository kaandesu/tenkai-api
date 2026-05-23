package database

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"founders-toolkit-api/models"
	"strconv"
	"time"

	"gorm.io/gorm"
)

func (s *Service) GetOrCreateReferral(userID int64) (*models.Referral, error) {
	var referral models.Referral
	err := s.DB.Where("user_id = ?", userID).First(&referral).Error
	if err == nil {
		return &referral, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return nil, fmt.Errorf("failed to generate referral id: %w", err)
	}
	referral = models.Referral{
		ID:     hex.EncodeToString(b),
		UserID: userID,
	}
	if err := s.DB.Create(&referral).Error; err != nil {
		return nil, err
	}
	return &referral, nil
}

func (s *Service) GetReferralByID(id string) (*models.Referral, error) {
	var referral models.Referral
	err := s.DB.Where("id = ?", id).First(&referral).Error
	if err != nil {
		return nil, err
	}
	return &referral, nil
}

func (s *Service) ClaimReferral(referralID string, newUserID int64, referrerCredits int, signupCredits int) error {
	return s.DB.Transaction(func(tx *gorm.DB) error {
		var referral models.Referral
		if err := tx.Where("id = ?", referralID).First(&referral).Error; err != nil {
			return err
		}
		// Self-referral guard
		if referral.UserID == newUserID {
			return nil
		}

		// Award credits to new user and mark as referred (only if not already referred)
		result := tx.Model(&models.User{}).
			Where("id = ? AND referred_by IS NULL", newUserID).
			Updates(map[string]any{
				"referred_by": referralID,
				"credits":     gorm.Expr("credits + ?", signupCredits),
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			// Already claimed — skip silently
			return nil
		}

		// Award credits to referrer
		if err := tx.Model(&models.User{}).
			Where("id = ?", referral.UserID).
			UpdateColumn("credits", gorm.Expr("credits + ?", referrerCredits)).Error; err != nil {
			return err
		}

		// Increment uses_count
		return tx.Model(&models.Referral{}).
			Where("id = ?", referralID).
			Updates(map[string]any{
				"uses_count": gorm.Expr("uses_count + 1"),
				"updated_at": time.Now(),
			}).Error
	})
}

func (s *Service) GetReferralConfig() (referrerCredits int, signupCredits int, err error) {
	referrerCredits = 50
	signupCredits = 50
	if raw, e := s.GetConfig("referral_referrer_credits"); e == nil {
		if v, e := strconv.Atoi(raw); e == nil {
			referrerCredits = v
		}
	}
	if raw, e := s.GetConfig("referral_signup_credits"); e == nil {
		if v, e := strconv.Atoi(raw); e == nil {
			signupCredits = v
		}
	}
	return referrerCredits, signupCredits, nil
}

func (s *Service) UpdateReferralConfig(referrerCredits int, signupCredits int) error {
	if err := s.SetConfig("referral_referrer_credits", strconv.Itoa(referrerCredits)); err != nil {
		return err
	}
	return s.SetConfig("referral_signup_credits", strconv.Itoa(signupCredits))
}
