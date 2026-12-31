package service_test

import (
	"context"
	"testing"

	"equipment-inventory-service/internal/model"
	"equipment-inventory-service/internal/repository"
	"equipment-inventory-service/internal/service"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

type MockEquipmentRepo struct {
	mock.Mock
}

func (m *MockEquipmentRepo) ListCategories(ctx context.Context) ([]model.Category, error) {
	args := m.Called(ctx)
	return args.Get(0).([]model.Category), args.Error(1)
}
func (m *MockEquipmentRepo) CreateCategory(ctx context.Context, cat *model.Category) error {
	return m.Called(ctx, cat).Error(0)
}
func (m *MockEquipmentRepo) ListEquipments(ctx context.Context, f model.EquipmentFilter) ([]model.Equipment, error) {
	args := m.Called(ctx, f)
	return args.Get(0).([]model.Equipment), args.Error(1)
}
func (m *MockEquipmentRepo) GetByID(ctx context.Context, id uuid.UUID) (*model.Equipment, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Equipment), args.Error(1)
}
func (m *MockEquipmentRepo) CreateEquipment(ctx context.Context, eq *model.Equipment) error {
	return m.Called(ctx, eq).Error(0)
}
func (m *MockEquipmentRepo) UpdateEquipment(ctx context.Context, eq *model.Equipment) error {
	return m.Called(ctx, eq).Error(0)
}
func (m *MockEquipmentRepo) ArchiveEquipment(ctx context.Context, id uuid.UUID) error {
	return m.Called(ctx, id).Error(0)
}
func (m *MockEquipmentRepo) UpdateStockTx(ctx context.Context, id uuid.UUID, apply func(*model.Equipment) (*model.StockMovement, error)) (*model.Equipment, error) {
	args := m.Called(ctx, id)
	eq := args.Get(0).(*model.Equipment)
	if _, err := apply(eq); err != nil {
		return nil, err
	}
	return eq, args.Error(1)
}
func (m *MockEquipmentRepo) ReserveStockTx(ctx context.Context, req model.ReserveReleaseReq, fn func(int) string) (*model.Equipment, error) {
	args := m.Called(ctx, req, mock.Anything)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Equipment), args.Error(1)
}
func (m *MockEquipmentRepo) ReleaseStockTx(ctx context.Context, req model.ReserveReleaseReq, fn func(int) string) (*model.Equipment, error) {
	args := m.Called(ctx, req, mock.Anything)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Equipment), args.Error(1)
}

func TestComputeStockStatus(t *testing.T) {
	assert.Equal(t, model.StatusOutOfStock, service.ComputeStockStatus(0))
	assert.Equal(t, model.StatusLowStock, service.ComputeStockStatus(2))
	assert.Equal(t, model.StatusAvailable, service.ComputeStockStatus(5))
}

func TestCreateEquipment_Success(t *testing.T) {
	mockRepo := new(MockEquipmentRepo)
	svc := service.NewEquipmentService(mockRepo)

	req := model.CreateEquipmentReq{
		CategoryID:  uuid.New(),
		SKU:         "TEST-001",
		Name:        "Ventilator Test",
		MonthlyRate: 10000000,
		YearlyRate:  110000000,
		TotalStock:  2,
	}

	mockRepo.On("CreateEquipment", mock.Anything, mock.MatchedBy(func(eq *model.Equipment) bool {
		return eq.SKU == "TEST-001" && eq.AvailableStock == 2 && eq.Status == model.StatusLowStock
	})).Return(nil)

	res, err := svc.CreateEquipment(context.Background(), req)
	assert.NoError(t, err)
	assert.Equal(t, model.StatusLowStock, res.Status)
	mockRepo.AssertExpectations(t)
}

func TestReserveStock_Insufficient(t *testing.T) {
	mockRepo := new(MockEquipmentRepo)
	svc := service.NewEquipmentService(mockRepo)

	req := model.ReserveReleaseReq{
		EquipmentID: uuid.New(),
		Quantity:    5,
		ReferenceID: "CONTRACT-001",
	}

	mockRepo.On("ReserveStockTx", mock.Anything, req, mock.Anything).Return(nil, repository.ErrInsufficientStock)

	res, err := svc.ReserveStock(context.Background(), req)
	assert.Nil(t, res)
	assert.ErrorIs(t, err, repository.ErrInsufficientStock)
	mockRepo.AssertExpectations(t)
}

func TestReleaseStock_Success(t *testing.T) {
	mockRepo := new(MockEquipmentRepo)
	svc := service.NewEquipmentService(mockRepo)

	id := uuid.New()
	req := model.ReserveReleaseReq{EquipmentID: id, Quantity: 2, ReferenceID: "CONTRACT-001", ReleaseID: "REL-001"}
	expected := &model.Equipment{ID: id, AvailableStock: 6, Status: model.StatusAvailable}

	mockRepo.On("ReleaseStockTx", mock.Anything, req, mock.Anything).Return(expected, nil)

	res, err := svc.ReleaseStock(context.Background(), req)
	assert.NoError(t, err)
	assert.Equal(t, 6, res.AvailableStock)
	mockRepo.AssertExpectations(t)
}

func TestUpdateStock_KeepsRentedUnits(t *testing.T) {
	mockRepo := new(MockEquipmentRepo)
	svc := service.NewEquipmentService(mockRepo)
	id := uuid.New()
	mockRepo.On("UpdateStockTx", mock.Anything, id).Return(&model.Equipment{ID: id, TotalStock: 10, AvailableStock: 5}, nil)

	maintenance := 2
	res, err := svc.UpdateStock(context.Background(), id, model.UpdateStockReq{MaintenanceStock: &maintenance})
	assert.NoError(t, err)
	assert.Equal(t, 3, res.AvailableStock)

	total := 6
	_, err = svc.UpdateStock(context.Background(), id, model.UpdateStockReq{TotalStock: &total})
	assert.ErrorIs(t, err, repository.ErrInvalidStock)
}

func TestReleaseStock_RequiresReleaseID(t *testing.T) {
	svc := service.NewEquipmentService(new(MockEquipmentRepo))
	_, err := svc.ReleaseStock(context.Background(), model.ReserveReleaseReq{EquipmentID: uuid.New(), Quantity: 1, ReferenceID: "CONTRACT-001"})
	assert.ErrorIs(t, err, repository.ErrReleaseIDRequired)
}
