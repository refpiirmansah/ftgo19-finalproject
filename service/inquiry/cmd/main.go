package main

import (
	"inquiry-service/config"
	"inquiry-service/internal/client"
	"inquiry-service/internal/handler"
	"inquiry-service/internal/middleware"
	"inquiry-service/internal/repository"
	"inquiry-service/internal/usecase"
	"log"
	"net/http"
	"os"

	"github.com/joho/godotenv"
	"github.com/labstack/echo/v5"

	_ "inquiry-service/docs"
	echoSwagger "github.com/swaggo/echo-swagger/v2"
)

// @title Inquiry & Negotiation Service API
// @version 1.0
// @description Microservice Service 3 untuk pengajuan sewa, negosiasi harga, dan log email SMTP.
// @host localhost:8083
// @BasePath /
// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @securityDefinitions.apikey InternalAPIKey
// @in header
// @name X-Internal-API-Key
func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("warning: .env not loaded, using system env")
	}

	db, err := config.NewPostgresDB()
	if err != nil {
		log.Fatal("failed to connect database:", err)
	}

	repo := repository.NewInquiryRepository(db)
	equipmentClient := client.NewEquipmentClientFromEnv()
	emailSender := client.NewSMTPSenderFromEnv()
	vendorEmail := os.Getenv("VENDOR_EMAIL")

	uc := usecase.NewInquiryUsecase(repo, equipmentClient, emailSender, vendorEmail)
	h := handler.NewInquiryUsecase(uc)

	e := echo.New()
	e.GET("/swagger/*", echoSwagger.EchoWrapHandler())
	e.GET("/health", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{
			"status": "ok",
		})
	})

	api := e.Group("/api/v1/inquiries", middleware.JWTAuth(os.Getenv("JWT_SECRET")))
	api.POST("", h.Create)
	api.GET("", h.GetAll)
	api.GET("/:id", h.GetByID)
	api.POST("/:id/offers", h.SendOffer)
	api.PATCH("", h.Accept)
	api.PATCH("", h.Reject)
	api.GET("/:id/email-logs", h.GetEmailLogs)

	internal := e.Group("/api/v1/internal/inquiries", middleware.InternalAPIKey(os.Getenv("INTERNAL_API_KEY")))
	internal.GET("/:id", h.GetInternalByID)

	port := os.Getenv("API_PORT")
	if port == "" {
		port = "8083"
	}

	log.Println("inquiry-service running on :" + port)
	if err := e.Start(":" + port); err != nil {
		log.Fatal("server error:", err)
	}
}
