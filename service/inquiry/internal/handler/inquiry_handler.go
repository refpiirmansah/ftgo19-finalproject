package handler

import (
	"errors"
	"inquiry-service/internal/domain"
	"inquiry-service/internal/middleware"
	"inquiry-service/internal/model"
	"net/http"

	"github.com/labstack/echo/v5"
)

type InquiryHandler struct {
	usecase domain.InquiryUsecase
}

func NewInquiryUsecase(usecase domain.InquiryUsecase) *InquiryHandler {
	return &InquiryHandler{usecase: usecase}
}

func handleError(c *echo.Context, err error) error {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return c.JSON(http.StatusNotFound, model.ErrorResponse{Error: err.Error()})
	case errors.Is(err, domain.ErrForbidden), 
		errors.Is(err, domain.ErrNotVerified):
		return c.JSON(http.StatusForbidden, model.ErrorResponse{Error: err.Error()})
	case errors.Is(err, domain.ErrInvalidInput),
		errors.Is(err, domain.ErrInvalidStatus),
		errors.Is(err, domain.ErrNoOfferToAccept),
		errors.Is(err, domain.ErrEquipmentInvalid):
		return c.JSON(http.StatusBadRequest, model.ErrorResponse{Error: err.Error()})
	default:
		return c.JSON(http.StatusInternalServerError, model.ErrorResponse{Error: "internal server error"})
	}
}

// @Summary Membuat inquiry baru
// @Tags Inquiries
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param request body model.CreateInquiryRequest true "Data inquiry"
// @Success 201 {object} entity.Inquiry
// @Failure 400,401,403 {object} model.ErrorResponse
// @Router /api/v1/inquiries [post]
func (h *InquiryHandler) Create(c *echo.Context) error {
	user, ok := middleware.GetAuthUser(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, model.ErrorResponse{
			Error: "unauthorized",
		})
	}

	var req model.CreateInquiryRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, model.ErrorResponse{
			Error: "invalid request body",
		})
	} 

	items := make([]domain.CreateInquiryItemInput, 0, len(req.Items))
	for _, item := range req.Items {
		items = append(items, domain.CreateInquiryItemInput{
			EquipmentID: item.EquipmentID,
			Quantity: item.Quantity,
			BillingCycle: item.BillingCycle,
			Duration: item.Duration,
		})
	}

	inquiry, err := h.usecase.Create(c.Request().Context(), user, domain.CreateInquiryInput{
		Notes: req.Notes,
		Items: items,
	})
	if err != nil {
		return handleError(c, err)
	}

	return c.JSON(http.StatusCreated, inquiry) 
}

// @Summary Melihat semua inquiry
// @Tags Inquiries
// @Security BearerAuth
// @Produce json
// @Success 200 {array} entity.Inquiry
// @Failure 401 {object} model.ErrorResponse
// @Router /api/v1/inquiries [get]
func (h *InquiryHandler) GetAll(c *echo.Context) error {
	user, ok := middleware.GetAuthUser(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, model.ErrorResponse{
			Error: "unauthorized",
		})
	}

	inquiries, err := h.usecase.GetAll(c.Request().Context(), user)
	if err != nil {
		return handleError(c, err)
	}

	return c.JSON(http.StatusOK, inquiries) 
}

// @Summary Melihat inquiry beserta riwayat penawaran
// @Tags Inquiries
// @Security BearerAuth
// @Produce json
// @Param id path string true "Inquiry ID (UUID)"
// @Success 200 {object} entity.Inquiry
// @Failure 401,403,404 {object} model.ErrorResponse
// @Router /api/v1/inquiries/{id} [get]
func (h *InquiryHandler) GetByID(c *echo.Context) error {
	user, ok := middleware.GetAuthUser(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, model.ErrorResponse{
			Error: "unauthorized",
		})
	}

	inquiry, err := h.usecase.GetByID(c.Request().Context(), user, c.Param("id"))
	if err != nil {
		return handleError(c, err)
	}

	return c.JSON(http.StatusOK, inquiry)
}

// @Summary Detail inquiry untuk komunikasi internal (Service 4)
// @Tags Internal
// @Security InternalAPIKey
// @Produce json
// @Param id path string true "Inquiry ID (UUID)"
// @Success 200 {object} entity.Inquiry
// @Failure 401,404 {object} model.ErrorResponse
// @Router /api/v1/internal/inquiries/{id} [get]
func (h *InquiryHandler) GetInternalByID(c *echo.Context) error {
	inquiry, err := h.usecase.GetInternalByID(c.Request().Context(), c.Param("id"))
	if err != nil {
		return handleError(c, err)
	}

	return c.JSON(http.StatusOK, inquiry) 
}

// @Summary Kirim penawaran harga
// @Tags Inquiries
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path string true "Inquiry ID (UUID)"
// @Param request body model.SendOfferRequest true "Harga penawaran"
// @Success 201 {object} entity.Inquiry
// @Failure 400,401,403,404 {object} model.ErrorResponse
// @Router /api/v1/inquiries/{id}/offers [post]
func (h *InquiryHandler) SendOffer(c *echo.Context) error {
	user, ok := middleware.GetAuthUser(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, model.ErrorResponse{
			Error: "unauthorized",
		})
	}

	var req model.SendOfferRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, model.ErrorResponse{
			Error: "invalid request body",
		})
	}

	offer, err := h.usecase.SendOffer(c.Request().Context(), user, c.Param("id"), req.ProposedPrice, req.Message) 
	if err != nil {
		return handleError(c, err)
	}

	return c.JSON(http.StatusCreated, offer) 
}

// @Summary Menyetujui penawaran terakhir
// @Tags Inquiries
// @Security BearerAuth
// @Produce json
// @Param id path string true "Inquiry ID (UUID)"
// @Success 200 {object} entity.Inquiry
// @Failure 400,401,403,404 {object} model.ErrorResponse
// @Router /api/v1/inquiries/{id}/accept [patch]
func (h *InquiryHandler) Accept(c *echo.Context) error {
	user, ok := middleware.GetAuthUser(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, model.ErrorResponse{
			Error: "unauthorized",
		})
	}

	inquiry, err := h.usecase.Accept(c.Request().Context(), user, c.Param("id"))
	if err != nil {
		return handleError(c, err)
	}

	return c.JSON(http.StatusOK, inquiry) 
}

// @Summary Menolak dan membatalkan penawaran
// @Tags Inquiries
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path string true "Inquiry ID (UUID)"
// @Param request body model.RejectInquiryRequest false "Alasan (opsional)"
// @Success 200 {object} entity.Inquiry
// @Failure 400,401,403,404 {object} model.ErrorResponse
// @Router /api/v1/inquiries/{id}/reject [patch]
func (h *InquiryHandler) Reject(c *echo.Context) error {
	user, ok := middleware.GetAuthUser(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, model.ErrorResponse{
			Error: "unauthorized",
		})
	}

	var req model.RejectInquiryRequest
	if c.Request().ContentLength >0 {
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, model.ErrorResponse{
				Error: "invalid request body",
			})
		}
	}

	inquiry, err := h.usecase.Reject(c.Request().Context(), user, c.Param("id"), req.Reason)
	if err != nil {
		return handleError(c, err)
	}

	return c.JSON(http.StatusOK, inquiry) 
}

// @Summary Melihat log pengiriman email SMTP
// @Tags Inquiries
// @Security BearerAuth
// @Produce json
// @Param id path string true "Inquiry ID (UUID)"
// @Success 200 {object} entity.EmailLog
// @Failure 401,403,404 {object} model.ErrorResponse
// @Router /api/v1/inquiries/{id}/email-logs [get]
func (h *InquiryHandler) GetEmailLogs(c *echo.Context) error {
	user, ok := middleware.GetAuthUser(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, model.ErrorResponse{
			Error: "unauthorized",
		})
	}

	logs, err := h.usecase.GetEmailLogs(c.Request().Context(), user, c.Param("id"))
	if err != nil {
		return handleError(c, err)
	}

	return c.JSON(http.StatusOK, logs) 
}