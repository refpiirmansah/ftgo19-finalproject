package service

import (
	"context"

	"equipment-inventory-service/internal/model"

	"github.com/google/uuid"
)

type EquipmentService interface {
	ListCategories(ctx context.Context) ([]model.Category, error)
	CreateCategory(ctx context.Context, req model.CreateCategoryReq) (*model.Category, error)
	ListEquipments(ctx context.Context, filter model.EquipmentFilter) ([]model.Equipment, error)
	GetByID(ctx context.Context, id uuid.UUID) (*model.Equipment, error)
	CreateEquipment(ctx context.Context, req model.CreateEquipmentReq) (*model.Equipment, error)
	UpdateEquipment(ctx context.Context, id uuid.UUID, req model.UpdateEquipmentReq) (*model.Equipment, error)
	ArchiveEquipment(ctx context.Context, id uuid.UUID) error
	UpdateStock(ctx context.Context, id uuid.UUID, req model.UpdateStockReq) (*model.Equipment, error)
	ReserveStock(ctx context.Context, req model.ReserveReleaseReq) (*model.Equipment, error)
	ReleaseStock(ctx context.Context, req model.ReserveReleaseReq) (*model.Equipment, error)
}
