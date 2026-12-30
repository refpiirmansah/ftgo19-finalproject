package config

import (
	"errors"
	"inquiry-service/internal/entity"
	"os"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func NewPostgresDB() (*gorm.DB, error) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return nil, errors.New("DATABASE_URL is empty")
	}

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		return nil, err
	}

	if err := db.AutoMigrate(
		&entity.Inquiry{},
		&entity.InquiryItem{},
		&entity.InquiryOffer{},
		&entity.EmailLog{},
	); err != nil {
		return nil, err
	}

	return db, nil
}