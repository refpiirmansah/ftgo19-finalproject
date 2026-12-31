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
	return r.db.WithContext(ctx).
		Omit("Category", "TotalStock", "AvailableStock", "MaintenanceStock", "Status").
		Save(eq).Error
}

func (r *equipmentRepo) ArchiveEquipment(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var eq model.Equipment
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&eq, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		if eq.AvailableStock+eq.MaintenanceStock < eq.TotalStock {
			return ErrEquipmentRented
		}
		if err := tx.Model(&eq).Update("status", model.StatusArchived).Error; err != nil {
			return err
		}
		return tx.Delete(&eq).Error
	})
}

func (r *equipmentRepo) UpdateStockTx(ctx context.Context, id uuid.UUID, apply func(*model.Equipment) (*model.StockMovement, error)) (*model.Equipment, error) {
	var eq model.Equipment
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&eq, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		movement, err := apply(&eq)
		if err != nil {
			return err
		}
		if err := tx.Save(&eq).Error; err != nil {
			return err
		}
		return tx.Create(movement).Error
	})
	if err != nil {
		return nil, err
	}
	return &eq, nil
}

func sumMovements(tx *gorm.DB, req model.ReserveReleaseReq, action string) (int, error) {
	var total int
	err := tx.Model(&model.StockMovement{}).
		Select("COALESCE(SUM(quantity), 0)").
		Where("reference_id = ? AND equipment_id = ? AND action = ?", req.ReferenceID, req.EquipmentID, action).
		Scan(&total).Error
	return total, err
}

func checkRelease(reserved, released, qty int) error {
	if reserved == 0 {
		return ErrReservationNotFound
	}
	if qty > reserved-released {
		return ErrReleaseExceedsReserved
	}
	return nil
}

func (r *equipmentRepo) ReserveStockTx(ctx context.Context, req model.ReserveReleaseReq, computeStatus func(int) string) (*model.Equipment, error) {
	var updated model.Equipment
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&updated, "id = ?", req.EquipmentID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		reserved, err := sumMovements(tx, req, "RESERVE")
		if err != nil {
			return err
		}
		if reserved > 0 {
			if reserved != req.Quantity {
				return ErrReferenceConflict
			}
			return nil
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
		reserved, err := sumMovements(tx, req, "RESERVE")
		if err != nil {
			return err
		}
		var previous []model.StockMovement
		if err := tx.Where("reference_id = ? AND equipment_id = ? AND action = ? AND release_id = ?",
			req.ReferenceID, req.EquipmentID, "RELEASE", req.ReleaseID).Limit(1).Find(&previous).Error; err != nil {
			return err
		}
		if len(previous) > 0 {
			if previous[0].Quantity != req.Quantity {
				return ErrReleaseIDConflict
			}
			return nil
		}
		released, err := sumMovements(tx, req, "RELEASE")
		if err != nil {
			return err
		}
		if err := checkRelease(reserved, released, req.Quantity); err != nil {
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
			ReleaseID:   req.ReleaseID,
			Notes:       req.Notes,
		}).Error
	})
	return &updated, err
}
