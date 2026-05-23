package database

import (
	"errors"
	"log"
	"os"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var (
	ErrAlreadyHired        = errors.New("agent already hired for this company")
	ErrInsufficientCredits = errors.New("insufficient credits")
	ErrAgentNotAvailable   = errors.New("agent is not available in the marketplace")
	ErrAlreadyInvested     = errors.New("investment already claimed")
)

type Service struct {
	DB *gorm.DB
}

func New() *Service {
	dsn := os.Getenv("DB_URL")

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatal("failed to connect database: ", err)
	}

	return &Service{DB: db}
}
