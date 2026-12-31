package domain

import (
	"context"
	"errors"
	"inquiry-service/internal/entity"
)

var (
	ErrNotFound         = errors.New("Data not found")
	ErrInvalidInput     = errors.New("Invalid input")
	ErrUnauthorized     = errors.New("Unauthorized")
	ErrForbidden        = errors.New("Forbidden")
	ErrNotVerified      = errors.New("Hospital is not verified")
	ErrInvalidStatus    = errors.New("Invalid Inquiry status transition")
	ErrNoOfferToAccept  = errors.New("No offer available to accept")
	ErrEquipmentInvalid = errors.New("Equipment not found or unavailable")
)

// Dari JWT claim yang dibuat service 1
type AuthUser struct {
	UserID       string
	Role         string
	HospitalID   string
	HospitalName string
	Email        string
	IsVerified   bool
}

// Ringkasan alat service 2
type EquipmentInfo struct {
	ID             string
	Name           string
	MonthlyPrice   int64
	YearlyPrice    int64
	AvailableStock int
}

type InquiryRepository interface {
	Create(ctx context.Context, inquiry *entity.Inquiry) error
	GetAll(ctx context.Context, hospitalID string) ([]entity.Inquiry, error)
	GetByID(ctx context.Context, id string) (*entity.Inquiry, error)
	CreateOfferAndSetNegotiating(ctx context.Context, offer *entity.InquiryOffer) error
	UpdateStatus(ctx context.Context, inquiry *entity.Inquiry) error
	CreateEmailLog(ctx context.Context, log *entity.EmailLog) error
	GetEmailLogs(ctx context.Context, inquiryID string) ([]entity.EmailLog, error)
}

// membungkus HTTP call ke Service 2 agar mudah di-mock saat unit test
type EquipmentClient interface {
	GetByID(ctx context.Context, equipmentID string) (*EquipmentInfo, error)
}

// membungkus pengiriman SMTP agar unit test tidak mengirim email sungguhan
type EmailSender interface {
	Send(to, subject, body string) error
}

type CreateInquiryItemInput struct {
	EquipmentID string
	Quantity int
	BillingCycle string
	Duration int
}

type CreateInquiryInput struct {
	Notes *string
	Items []CreateInquiryItemInput
}

type InquiryUsecase interface {
	Create(ctx context.Context, user AuthUser, input CreateInquiryInput) (*entity.Inquiry, error)
	GetAll(ctx context.Context, user AuthUser) ([]entity.Inquiry, error)
	GetByID(ctx context.Context, user AuthUser, id string) (*entity.Inquiry, error)
	GetInternalByID(ctx context.Context, inquiryID string) (*entity.Inquiry, error)
	SendOffer(ctx context.Context, user AuthUser, inquiryID string, proposedPrice int64, message *string) (*entity.InquiryOffer, error)
	Accept(ctx context.Context, user AuthUser, inquiryID string) (*entity.Inquiry, error)
	Reject(ctx context.Context, user AuthUser, inquiryID string, reason *string) (*entity.Inquiry, error)
	GetEmailLogs(ctx context.Context, user AuthUser, inquiryID string) ([]entity.EmailLog, error)
}