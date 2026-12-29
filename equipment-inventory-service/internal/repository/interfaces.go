package repository

import (
	"context"
	"errors"

	"equipment-inventory-service/internal/model"

	"github.com/google/uuid"
)

var (
	ErrNotFound          = errors.New("equipment not found")
	ErrInsufficientStock = errors.New("insufficient available stock")
	ErrUnavailable       = errors.New("equipment is currently unavailable for rental")
)

type EquipmentRepository interface {
	ListCategories(ctx context.Context) ([]model.Category, error)
	CreateCategory(ctx context.Context, cat *model.Category) error

	ListEquipments(ctx context.Context, filter model.EquipmentFilter) ([]model.Equipment, error)
	GetByID(ctx context.Context, id uuid.UUID) (*model.Equipment, error)
	CreateEquipment(ctx context.Context, eq *model.Equipment) error
	UpdateEquipment(ctx context.Context, eq *model.Equipment) error
	ArchiveEquipment(ctx context.Context, id uuid.UUID) error

	UpdateStockWithLog(ctx context.Context, eq *model.Equipment, log *model.StockMovement) error
	ReserveStockTx(ctx context.Context, req model.ReserveReleaseReq, computeStatus func(avail int) string) (*model.Equipment, error)
	ReleaseStockTx(ctx context.Context, req model.ReserveReleaseReq, computeStatus func(avail int) string) (*model.Equipment, error)
}
