package handler

import (
	"errors"
	"log"
	"net/http"
	"strings"

	"equipment-inventory-service/internal/model"
	"equipment-inventory-service/internal/repository"
	"equipment-inventory-service/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type EquipmentHandler struct {
	svc service.EquipmentService
}

func NewEquipmentHandler(svc service.EquipmentService) *EquipmentHandler {
	return &EquipmentHandler{svc: svc}
}

// ListCategories godoc
// @Summary Daftar kategori alat medis
// @Tags Categories
// @Produce json
// @Success 200 {array} model.Category
// @Router /api/v1/categories [get]
func (h *EquipmentHandler) ListCategories(c *gin.Context) {
	data, err := h.svc.ListCategories(c.Request.Context())
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, data)
}

// CreateCategory godoc
// @Summary Tambah kategori alat baru
// @Tags Categories
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param body body model.CreateCategoryReq true "Payload kategori"
// @Success 201 {object} model.Category
// @Router /api/v1/categories [post]
func (h *EquipmentHandler) CreateCategory(c *gin.Context) {
	var req model.CreateCategoryReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": bindMessage(err)})
		return
	}
	data, err := h.svc.CreateCategory(c.Request.Context(), req)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusCreated, data)
}

// ListEquipments godoc
// @Summary Katalog alat medis
// @Tags Equipments
// @Produce json
// @Param search query string false "Cari nama, brand, atau SKU"
// @Param category_id query string false "Filter UUID kategori"
// @Param status query string false "AVAILABLE | LOW_STOCK | OUT_OF_STOCK | MAINTENANCE"
// @Param available_only query bool false "Hanya yang tersedia"
// @Success 200 {array} model.Equipment
// @Router /api/v1/equipments [get]
func (h *EquipmentHandler) ListEquipments(c *gin.Context) {
	f := model.EquipmentFilter{
		Search:        c.Query("search"),
		CategoryID:    c.Query("category_id"),
		Status:        c.Query("status"),
		AvailableOnly: c.Query("available_only") == "true",
	}
	if f.CategoryID != "" {
		if _, err := uuid.Parse(f.CategoryID); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "category_id tidak valid"})
			return
		}
	}
	data, err := h.svc.ListEquipments(c.Request.Context(), f)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, data)
}

// GetEquipmentByID godoc
// @Summary Detail spesifikasi alat & harga sewa
// @Tags Equipments
// @Produce json
// @Param id path string true "Equipment UUID"
// @Success 200 {object} model.Equipment
// @Failure 404 {object} map[string]string
// @Router /api/v1/equipments/{id} [get]
func (h *EquipmentHandler) GetEquipmentByID(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "UUID tidak valid"})
		return
	}
	data, err := h.svc.GetByID(c.Request.Context(), id)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, data)
}

// CreateEquipment godoc
// @Summary Tambah master data alat baru
// @Tags Equipments
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param body body model.CreateEquipmentReq true "Payload alat baru"
// @Success 201 {object} model.Equipment
// @Router /api/v1/equipments [post]
func (h *EquipmentHandler) CreateEquipment(c *gin.Context) {
	var req model.CreateEquipmentReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": bindMessage(err)})
		return
	}
	data, err := h.svc.CreateEquipment(c.Request.Context(), req)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusCreated, data)
}

// UpdateEquipment godoc
// @Summary Ubah spesifikasi atau harga dasar alat
// @Tags Equipments
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path string true "Equipment UUID"
// @Param body body model.UpdateEquipmentReq true "Payload update"
// @Success 200 {object} model.Equipment
// @Router /api/v1/equipments/{id} [put]
func (h *EquipmentHandler) UpdateEquipment(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "UUID tidak valid"})
		return
	}
	var req model.UpdateEquipmentReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": bindMessage(err)})
		return
	}
	data, err := h.svc.UpdateEquipment(c.Request.Context(), id, req)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, data)
}

// ArchiveEquipment godoc
// @Summary Mengarsipkan alat dari katalog (soft delete)
// @Tags Equipments
// @Security BearerAuth
// @Param id path string true "Equipment UUID"
// @Success 200 {object} map[string]string
// @Router /api/v1/equipments/{id} [delete]
func (h *EquipmentHandler) ArchiveEquipment(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "UUID tidak valid"})
		return
	}
	if err := h.svc.ArchiveEquipment(c.Request.Context(), id); err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "equipment archived"})
}

// UpdateStock godoc
// @Summary Update stok fisik atau status maintenance
// @Tags Equipments
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path string true "Equipment UUID"
// @Param body body model.UpdateStockReq true "Payload stok"
// @Success 200 {object} model.Equipment
// @Router /api/v1/equipments/{id}/stock [patch]
func (h *EquipmentHandler) UpdateStock(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "UUID tidak valid"})
		return
	}
	var req model.UpdateStockReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": bindMessage(err)})
		return
	}
	data, err := h.svc.UpdateStock(c.Request.Context(), id, req)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, data)
}

// ReserveStock godoc
// @Summary Mengunci/mengurangi stok tersedia (INTERNAL)
// @Tags Internal
// @Security InternalKey
// @Accept json
// @Produce json
// @Param body body model.ReserveReleaseReq true "Payload reservasi"
// @Success 200 {object} model.Equipment
// @Failure 409 {object} map[string]string
// @Router /api/v1/internal/equipments/reserve [post]
func (h *EquipmentHandler) ReserveStock(c *gin.Context) {
	var req model.ReserveReleaseReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": bindMessage(err)})
		return
	}
	data, err := h.svc.ReserveStock(c.Request.Context(), req)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, data)
}

// ReleaseStock godoc
// @Summary Mengembalikan stok saat masa sewa berakhir (INTERNAL)
// @Tags Internal
// @Security InternalKey
// @Accept json
// @Produce json
// @Param body body model.ReserveReleaseReq true "Payload rilis"
// @Success 200 {object} model.Equipment
// @Router /api/v1/internal/equipments/release [post]
func (h *EquipmentHandler) ReleaseStock(c *gin.Context) {
	var req model.ReserveReleaseReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": bindMessage(err)})
		return
	}
	data, err := h.svc.ReleaseStock(c.Request.Context(), req)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, data)
}

func writeError(c *gin.Context, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, repository.ErrNotFound), errors.Is(err, repository.ErrReservationNotFound):
		status = http.StatusNotFound
	case errors.Is(err, repository.ErrReleaseIDRequired):
		status = http.StatusBadRequest
	case errors.Is(err, repository.ErrInsufficientStock), errors.Is(err, repository.ErrUnavailable),
		errors.Is(err, repository.ErrReleaseExceedsReserved), errors.Is(err, repository.ErrReleaseIDConflict),
		errors.Is(err, repository.ErrReferenceConflict), errors.Is(err, repository.ErrInvalidStock),
		errors.Is(err, repository.ErrEquipmentRented):
		status = http.StatusConflict
	case errors.Is(err, gorm.ErrDuplicatedKey):
		c.JSON(http.StatusConflict, gin.H{"error": "data sudah ada"})
		return
	case errors.Is(err, gorm.ErrForeignKeyViolated):
		c.JSON(http.StatusBadRequest, gin.H{"error": "data referensi tidak ditemukan"})
		return
	}
	if status == http.StatusInternalServerError {
		log.Printf("%s %s: %v", c.Request.Method, c.FullPath(), err)
		c.JSON(status, gin.H{"error": "terjadi kesalahan pada server"})
		return
	}
	c.JSON(status, gin.H{"error": err.Error()})
}

func bindMessage(err error) string {
	var fields validator.ValidationErrors
	if !errors.As(err, &fields) {
		return "format request tidak valid"
	}
	names := make([]string, 0, len(fields))
	for _, f := range fields {
		names = append(names, f.Field())
	}
	return "input tidak valid pada field: " + strings.Join(names, ", ")
}
