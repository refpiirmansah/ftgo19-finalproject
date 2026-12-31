package repository

import (
	"context"
	"errors"
	"inquiry-service/internal/domain"
	"inquiry-service/internal/entity"

	"gorm.io/gorm"
)

type inquiryRepository struct {
	db *gorm.DB
}

func NewInquiryRepository(db *gorm.DB) domain.InquiryRepository {
	return &inquiryRepository{db: db}
}

func (r *inquiryRepository) Create(ctx context.Context, inquiry *entity.Inquiry) error {
	return r.db.WithContext(ctx).Create(inquiry).Error
}
	
func (r *inquiryRepository) GetAll(ctx context.Context, hospitalID string) ([]entity.Inquiry, error) {
	var inquiries []entity.Inquiry

	query := r.db.WithContext(ctx).Preload("Items").Order("created_at desc")

	if hospitalID != "" {
		query = query.Where("hospital_id = ?", hospitalID)
	}

	if err := query.Find(&inquiries).Error; err != nil {
		return nil, err
	}
	return inquiries, nil
}
	
func (r *inquiryRepository) GetByID(ctx context.Context, id string) (*entity.Inquiry, error) {
	var inquiry entity.Inquiry

	err := r.db.WithContext(ctx).
				Preload("Items").
				Preload("Offers", func (db *gorm.DB) *gorm.DB {
					return db.Order("created_at asc")
				}).
				Where("id = ?", id).
				First(&inquiry).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}

	return &inquiry, nil
}
	
func (r *inquiryRepository) CreateOfferAndSetNegotiating(ctx context.Context, offer *entity.InquiryOffer) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		err := tx.Create(offer).Error
		if err != nil {
			return err
		}

		res := tx.Model(&entity.Inquiry{}).
					Where("id = ?", offer.InquiryID).
					Updates(map[string]interface{}{
						"status": entity.StatusNegotiating,
						"updated_at": offer.CreatedAt,
					})

		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return domain.ErrNotFound
		}
		return nil
	})
}
	
func (r *inquiryRepository) UpdateStatus(ctx context.Context, inquiry *entity.Inquiry) error {
	res := r.db.WithContext(ctx).
			Model(&entity.Inquiry{}).
			Where("id = ?", inquiry.ID).
			Updates(map[string]interface{}{
				"status": inquiry.Status,
				"agreed_price": inquiry.AgreedPrice,
				"notes": inquiry.Notes,
				"closed_by": inquiry.ClosedBy,
				"closed_at": inquiry.ClosedAt,
				"updated_at": inquiry.UpdatedAt,
			})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return domain.ErrNotFound
	}

	return nil
}
	
func (r *inquiryRepository) CreateEmailLog(ctx context.Context, log *entity.EmailLog) error {
	return r.db.WithContext(ctx).Create(log).Error
}
	
func (r *inquiryRepository) GetEmailLogs(ctx context.Context, inquiryID string) ([]entity.EmailLog, error) {
	var logs []entity.EmailLog
	
	if err := r.db.WithContext(ctx).Where("inquiry_id = ?", inquiryID).Order("created_at desc").Find(&logs).Error; err != nil {
		return nil, err
	}
	return logs, nil
}