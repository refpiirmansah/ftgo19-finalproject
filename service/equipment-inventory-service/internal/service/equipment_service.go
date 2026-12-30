package service

import (
	"context"
	"strings"

	"equipment-inventory-service/internal/model"
	"equipment-inventory-service/internal/repository"

	"github.com/google/uuid"
)

type equipmentService struct {
	repo repository.EquipmentRepository
}

func NewEquipmentService(repo repository.EquipmentRepository) EquipmentService {
	return &equipmentService{repo: repo}
}

// ComputeStockStatus menentukan status otomatis berdasarkan jumlah stok tersedia.
func ComputeStockStatus(available int) string {
	switch {
	case available <= 0:
		return model.StatusOutOfStock
	case available <= 2:
		return model.StatusLowStock
	default:
		return model.StatusAvailable
	}
}

func (s *equipmentService) ListCategories(ctx context.Context) ([]model.Category, error) {
	return s.repo.ListCategories(ctx)
}

func (s *equipmentService) CreateCategory(ctx context.Context, req model.CreateCategoryReq) (*model.Category, error) {
	cat := &model.Category{
		ID:          uuid.New(),
		Name:        req.Name,
		Description: req.Description,
	}
	if err := s.repo.CreateCategory(ctx, cat); err != nil {
		return nil, err
	}
	return cat, nil
}

func (s *equipmentService) ListEquipments(ctx context.Context, f model.EquipmentFilter) ([]model.Equipment, error) {
	return s.repo.ListEquipments(ctx, f)
}

func (s *equipmentService) GetByID(ctx context.Context, id uuid.UUID) (*model.Equipment, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *equipmentService) CreateEquipment(ctx context.Context, req model.CreateEquipmentReq) (*model.Equipment, error) {
	specs := req.Specs
	if len(specs) == 0 {
		specs = []byte("{}")
	}
	eq := &model.Equipment{
		ID:             uuid.New(),
		CategoryID:     req.CategoryID,
		SKU:            req.SKU,
		Name:           req.Name,
		Brand:          req.Brand,
		Model:          req.Model,
		Description:    req.Description,
		Specs:          specs,
		MonthlyRate:    req.MonthlyRate,
		YearlyRate:     req.YearlyRate,
		TotalStock:     req.TotalStock,
		AvailableStock: req.TotalStock,
		Status:         ComputeStockStatus(req.TotalStock),
	}
	if err := s.repo.CreateEquipment(ctx, eq); err != nil {
		return nil, err
	}
	return eq, nil
}

func (s *equipmentService) UpdateEquipment(ctx context.Context, id uuid.UUID, req model.UpdateEquipmentReq) (*model.Equipment, error) {
	eq, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.Name != "" {
		eq.Name = req.Name
	}
	if req.Brand != "" {
		eq.Brand = req.Brand
	}
	if req.Model != "" {
		eq.Model = req.Model
	}
	if req.Description != "" {
		eq.Description = req.Description
	}
	if len(req.Specs) > 0 {
		eq.Specs = req.Specs
	}
	if req.MonthlyRate != nil {
		eq.MonthlyRate = *req.MonthlyRate
	}
	if req.YearlyRate != nil {
		eq.YearlyRate = *req.YearlyRate
	}
	if err := s.repo.UpdateEquipment(ctx, eq); err != nil {
		return nil, err
	}
	return eq, nil
}

func (s *equipmentService) ArchiveEquipment(ctx context.Context, id uuid.UUID) error {
	return s.repo.ArchiveEquipment(ctx, id)
}

func (s *equipmentService) UpdateStock(ctx context.Context, id uuid.UUID, req model.UpdateStockReq) (*model.Equipment, error) {
	return s.repo.UpdateStockTx(ctx, id, func(eq *model.Equipment) (*model.StockMovement, error) {
		rented := eq.TotalStock - eq.AvailableStock - eq.MaintenanceStock
		if rented < 0 {
			rented = 0
		}

		total, maintenance := eq.TotalStock, eq.MaintenanceStock
		if req.TotalStock != nil {
			total = *req.TotalStock
		}
		if req.MaintenanceStock != nil {
			maintenance = *req.MaintenanceStock
		}
		available := total - maintenance - rented
		if total < 0 || maintenance < 0 || available < 0 {
			return nil, repository.ErrInvalidStock
		}

		qty := 1
		if diff := total - eq.TotalStock; diff != 0 {
			qty = abs(diff)
		}
		eq.TotalStock, eq.MaintenanceStock, eq.AvailableStock = total, maintenance, available

		switch {
		case req.Status == model.StatusMaintenance:
			eq.Status = model.StatusMaintenance
		case req.Status == "" && eq.Status == model.StatusMaintenance:
		default:
			eq.Status = ComputeStockStatus(available)
		}

		return &model.StockMovement{
			EquipmentID: eq.ID,
			Action:      "ADJUST",
			Quantity:    qty,
			Notes:       req.Notes,
		}, nil
	})
}

func (s *equipmentService) ReserveStock(ctx context.Context, req model.ReserveReleaseReq) (*model.Equipment, error) {
	return s.repo.ReserveStockTx(ctx, req, ComputeStockStatus)
}

func (s *equipmentService) ReleaseStock(ctx context.Context, req model.ReserveReleaseReq) (*model.Equipment, error) {
	req.ReleaseID = strings.TrimSpace(req.ReleaseID)
	if req.ReleaseID == "" {
		return nil, repository.ErrReleaseIDRequired
	}
	return s.repo.ReleaseStockTx(ctx, req, ComputeStockStatus)
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
