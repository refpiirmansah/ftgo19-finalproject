package repository

import (
	"context"
	"errors"

	"equipment-inventory-service/internal/model"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type equipmentRepo struct {
	db *gorm.DB
}

func NewEquipmentRepository(db *gorm.DB) EquipmentRepository {
	return &equipmentRepo{db: db}
}

func (r *equipmentRepo) ListCategories(ctx context.Context) ([]model.Category, error) {
	var cats []model.Category
	return cats, r.db.WithContext(ctx).Order("name asc").Find(&cats).Error
}

func (r *equipmentRepo) CreateCategory(ctx context.Context, cat *model.Category) error {
	return r.db.WithContext(ctx).Create(cat).Error
}

func (r *equipmentRepo) ListEquipments(ctx context.Context, f model.EquipmentFilter) ([]model.Equipment, error) {
	var items []model.Equipment
	q := r.db.WithContext(ctx).Preload("Category")
	if f.Search != "" {
		like := "%" + f.Search + "%"
		q = q.Where("name ILIKE ? OR brand ILIKE ? OR sku ILIKE ?", like, like, like)
	}
	if f.CategoryID != "" {
		q = q.Where("category_id = ?", f.CategoryID)
	}
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if f.AvailableOnly {
		q = q.Where("available_stock > 0 AND status IN (?, ?)", model.StatusAvailable, model.StatusLowStock)
	}
	return items, q.Order("created_at desc").Find(&items).Error
}

func (r *equipmentRepo) GetByID(ctx context.Context, id uuid.UUID) (*model.Equipment, error) {
	var eq model.Equipment
	err := r.db.WithContext(ctx).Preload("Category").First(&eq, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	return &eq, err
}

func (r *equipmentRepo) CreateEquipment(ctx context.Context, eq *model.Equipment) error {
	return r.db.WithContext(ctx).Create(eq).Error
}

func (r *equipmentRepo) UpdateEquipment(ctx context.Context, eq *model.Equipment) error {
	return r.db.WithContext(ctx).Save(eq).Error
}

func (r *equipmentRepo) ArchiveEquipment(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&model.Equipment{}).Where("id = ?", id).Update("status", model.StatusArchived)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrNotFound
		}
		return tx.Delete(&model.Equipment{}, "id = ?", id).Error
	})
}

func (r *equipmentRepo) UpdateStockWithLog(ctx context.Context, eq *model.Equipment, log *model.StockMovement) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(eq).Error; err != nil {
			return err
		}
		return tx.Create(log).Error
	})
}

func (r *equipmentRepo) ReserveStockTx(ctx context.Context, req model.ReserveReleaseReq, computeStatus func(int) string) (*model.Equipment, error) {
	var updated model.Equipment
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing model.StockMovement
		if err := tx.Where("reference_id = ? AND action = ?", req.ReferenceID, "RESERVE").First(&existing).Error; err == nil {
			return tx.First(&updated, "id = ?", req.EquipmentID).Error
		}

		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&updated, "id = ?", req.EquipmentID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		if updated.Status == model.StatusMaintenance || updated.Status == model.StatusArchived {
			return ErrUnavailable
		}
		if updated.AvailableStock < req.Quantity {
			return ErrInsufficientStock
		}

		updated.AvailableStock -= req.Quantity
		updated.Status = computeStatus(updated.AvailableStock)
		if err := tx.Save(&updated).Error; err != nil {
			return err
		}
		return tx.Create(&model.StockMovement{
			EquipmentID: updated.ID,
			Action:      "RESERVE",
			Quantity:    req.Quantity,
			ReferenceID: req.ReferenceID,
			Notes:       req.Notes,
		}).Error
	})
	return &updated, err
}

func (r *equipmentRepo) ReleaseStockTx(ctx context.Context, req model.ReserveReleaseReq, computeStatus func(int) string) (*model.Equipment, error) {
	var updated model.Equipment
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&updated, "id = ?", req.EquipmentID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		newAvail := updated.AvailableStock + req.Quantity
		maxAvail := updated.TotalStock - updated.MaintenanceStock
		if newAvail > maxAvail {
			newAvail = maxAvail
		}
		updated.AvailableStock = newAvail
		if updated.Status != model.StatusMaintenance {
			updated.Status = computeStatus(updated.AvailableStock)
		}
		if err := tx.Save(&updated).Error; err != nil {
			return err
		}
		return tx.Create(&model.StockMovement{
			EquipmentID: updated.ID,
			Action:      "RELEASE",
			Quantity:    req.Quantity,
			ReferenceID: req.ReferenceID,
			Notes:       req.Notes,
		}).Error
	})
	return &updated, err
}
