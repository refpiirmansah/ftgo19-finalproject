package main

import (
	"log"

	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	_ "equipment-inventory-service/docs"
	"equipment-inventory-service/internal/config"
	"equipment-inventory-service/internal/handler"
	"equipment-inventory-service/internal/middleware"
	"equipment-inventory-service/internal/repository"
	"equipment-inventory-service/internal/service"
)

// @title MedRent Equipment & Inventory Service API
// @version 1.0
// @description Service 2: Katalog alat kesehatan, kategori, status barang, dan reservasi/rilis stok.
// @host localhost:8082
// @BasePath /
// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @securityDefinitions.apikey InternalKey
// @in header
// @name X-Internal-API-Key
func main() {
	cfg := config.Load()

	db, err := gorm.Open(postgres.Open(cfg.DSN), &gorm.Config{TranslateError: true})
	if err != nil {
		log.Fatalf("gagal koneksi PostgreSQL: %v", err)
	}

	repo := repository.NewEquipmentRepository(db)
	svc := service.NewEquipmentService(repo)
	h := handler.NewEquipmentHandler(svc)

	r := gin.Default()
	r.GET("/health", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok", "service": "equipment-inventory-service"}) })
	r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))

	v1 := r.Group("/api/v1")
	{
		// PUBLIC
		v1.GET("/categories", h.ListCategories)
		v1.GET("/equipments", h.ListEquipments)
		v1.GET("/equipments/:id", h.GetEquipmentByID)

		// VENDOR_ADMIN only
		admin := v1.Group("", middleware.JWTAuth(cfg.JWTSecret), middleware.RequireRoles("VENDOR_ADMIN"))
		{
			admin.POST("/categories", h.CreateCategory)
			admin.POST("/equipments", h.CreateEquipment)
			admin.PUT("/equipments/:id", h.UpdateEquipment)
			admin.DELETE("/equipments/:id", h.ArchiveEquipment)
		}

		// VENDOR_ADMIN & VENDOR_STAFF
		staff := v1.Group("", middleware.JWTAuth(cfg.JWTSecret), middleware.RequireRoles("VENDOR_ADMIN", "VENDOR_STAFF"))
		{
			staff.PATCH("/equipments/:id/stock", h.UpdateStock)
		}

		// INTERNAL (Service-to-Service)
		internal := v1.Group("/internal", middleware.InternalAPIKey(cfg.InternalAPIKey))
		{
			internal.POST("/equipments/reserve", h.ReserveStock)
			internal.POST("/equipments/release", h.ReleaseStock)
		}
	}

	log.Printf("Equipment & Inventory Service running on :%s", cfg.Port)
	log.Fatal(r.Run(":" + cfg.Port))
}
