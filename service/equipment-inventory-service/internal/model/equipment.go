package model

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

const (
	StatusAvailable   = "AVAILABLE"
	StatusLowStock    = "LOW_STOCK"
	StatusOutOfStock  = "OUT_OF_STOCK"
	StatusMaintenance = "MAINTENANCE"
	StatusArchived    = "ARCHIVED"
)

type Category struct {
	ID          uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	Name        string    `gorm:"size:100;uniqueIndex;not null" json:"name"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type Equipment struct {
	ID               uuid.UUID      `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	CategoryID       uuid.UUID      `gorm:"type:uuid;not null;index" json:"category_id"`
	Category         *Category      `gorm:"foreignKey:CategoryID" json:"category,omitempty"`
	SKU              string         `gorm:"size:60;uniqueIndex;not null" json:"sku"`
	Name             string         `gorm:"size:180;not null" json:"name"`
	Brand            string         `gorm:"size:100" json:"brand"`
	Model            string         `gorm:"size:100" json:"model"`
	Description      string         `json:"description"`
	Specs            datatypes.JSON `gorm:"type:jsonb;default:'{}'" json:"specs" swaggertype:"object"`
	MonthlyRate      float64        `gorm:"type:numeric(14,2);not null" json:"monthly_rate"`
	YearlyRate       float64        `gorm:"type:numeric(14,2);not null" json:"yearly_rate"`
	TotalStock       int            `gorm:"not null" json:"total_stock"`
	AvailableStock   int            `gorm:"not null" json:"available_stock"`
	MaintenanceStock int            `gorm:"not null" json:"maintenance_stock"`
	Status           string         `gorm:"size:30;not null;index" json:"status"`
	CreatedAt        time.Time      `json:"created_at"`
	UpdatedAt        time.Time      `json:"updated_at"`
	DeletedAt        gorm.DeletedAt `gorm:"index" json:"-"`
}

type StockMovement struct {
	ID          uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	EquipmentID uuid.UUID `gorm:"type:uuid;not null;index" json:"equipment_id"`
	Action      string    `gorm:"size:30;not null" json:"action"`
	Quantity    int       `gorm:"not null" json:"quantity"`
	ReferenceID string    `gorm:"size:120" json:"reference_id"`
	ReleaseID   string    `gorm:"size:120;not null" json:"release_id,omitempty"`
	Notes       string    `json:"notes"`
	CreatedAt   time.Time `json:"created_at"`
}

// --- DTO ---
type CreateCategoryReq struct {
	Name        string `json:"name" binding:"required"`
	Description string `json:"description"`
}

type EquipmentFilter struct {
	Search        string
	CategoryID    string
	Status        string
	AvailableOnly bool
}

type CreateEquipmentReq struct {
	CategoryID  uuid.UUID      `json:"category_id" binding:"required"`
	SKU         string         `json:"sku" binding:"required"`
	Name        string         `json:"name" binding:"required"`
	Brand       string         `json:"brand"`
	Model       string         `json:"model"`
	Description string         `json:"description"`
	Specs       datatypes.JSON `json:"specs" swaggertype:"object"`
	MonthlyRate float64        `json:"monthly_rate" binding:"gte=0"`
	YearlyRate  float64        `json:"yearly_rate" binding:"gte=0"`
	TotalStock  int            `json:"total_stock" binding:"gt=0"`
}

type UpdateEquipmentReq struct {
	Name        string         `json:"name"`
	Brand       string         `json:"brand"`
	Model       string         `json:"model"`
	Description string         `json:"description"`
	Specs       datatypes.JSON `json:"specs" swaggertype:"object"`
	MonthlyRate *float64       `json:"monthly_rate" binding:"omitempty,gte=0"`
	YearlyRate  *float64       `json:"yearly_rate" binding:"omitempty,gte=0"`
}

type UpdateStockReq struct {
	TotalStock       *int   `json:"total_stock"`
	MaintenanceStock *int   `json:"maintenance_stock"`
	Status           string `json:"status" binding:"omitempty,oneof=AVAILABLE LOW_STOCK OUT_OF_STOCK MAINTENANCE"`
	Notes            string `json:"notes"`
}

type ReserveReleaseReq struct {
	EquipmentID uuid.UUID `json:"equipment_id" binding:"required"`
	Quantity    int       `json:"quantity" binding:"gt=0"`
	ReferenceID string    `json:"reference_id" binding:"required,max=120"`
	ReleaseID   string    `json:"release_id" binding:"max=120"`
	Notes       string    `json:"notes"`
}
