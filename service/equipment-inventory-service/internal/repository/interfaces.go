package repository

import (
	"context"
	"errors"

	"equipment-inventory-service/internal/model"

	"github.com/google/uuid"
)

var (
	ErrNotFound          = errors.New("alat tidak ditemukan")
	ErrInsufficientStock = errors.New("stok tersedia tidak mencukupi")
	ErrUnavailable       = errors.New("alat sedang tidak tersedia untuk disewa")

	ErrReservationNotFound    = errors.New("tidak ada reservasi untuk reference_id dan alat ini")
	ErrReleaseExceedsReserved = errors.New("jumlah pengembalian melebihi sisa unit yang disewa")
	ErrInvalidStock           = errors.New("stok tidak valid: nilai tidak boleh negatif dan total harus mencakup unit disewa dan maintenance")
	ErrReleaseIDRequired      = errors.New("release_id wajib diisi")
	ErrReleaseIDConflict      = errors.New("release_id sudah dipakai dengan jumlah berbeda")
	ErrReferenceConflict      = errors.New("reference_id sudah direservasi dengan jumlah berbeda")
	ErrEquipmentRented        = errors.New("alat masih disewa sehingga tidak dapat diarsipkan")
)

type EquipmentRepository interface {
	ListCategories(ctx context.Context) ([]model.Category, error)
	CreateCategory(ctx context.Context, cat *model.Category) error

	ListEquipments(ctx context.Context, filter model.EquipmentFilter) ([]model.Equipment, error)
	GetByID(ctx context.Context, id uuid.UUID) (*model.Equipment, error)
	CreateEquipment(ctx context.Context, eq *model.Equipment) error
	UpdateEquipment(ctx context.Context, eq *model.Equipment) error
	ArchiveEquipment(ctx context.Context, id uuid.UUID) error

	UpdateStockTx(ctx context.Context, id uuid.UUID, apply func(eq *model.Equipment) (*model.StockMovement, error)) (*model.Equipment, error)
	ReserveStockTx(ctx context.Context, req model.ReserveReleaseReq, computeStatus func(avail int) string) (*model.Equipment, error)
	ReleaseStockTx(ctx context.Context, req model.ReserveReleaseReq, computeStatus func(avail int) string) (*model.Equipment, error)
}
