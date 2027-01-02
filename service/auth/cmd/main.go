package main

import (
	"log"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"

	"auth/config"
	"auth/internal/handler"
	"auth/internal/repository"
	"auth/internal/usecase"
)

func main() {
	if err := godotenv.Load(); err != nil {
		if err := godotenv.Load("../.env"); err != nil {
			log.Printf("warning: .env file not loaded: %v", err)
		}
	}

	if os.Getenv("DATABASE_URL") == "" {
		log.Fatal("DATABASE_URL harus diisi di .env")
	}

	db, err := config.ConnectPostgreSQL()
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	defer db.Close()

	userRepo := &repository.UserRepository{DB: db}
	userService := usecase.NewUserService(userRepo)
	userHandler := handler.NewUserHandler(userService)

	router := gin.Default()

	router.GET("/users", userHandler.GetAllUsers)
	router.POST("auth/register", userHandler.RegisterUser)
	router.POST("/auth/login", userHandler.Login)
	router.POST("/auth/refresh", userHandler.RefreshToken)
	router.POST("/auth/logout", userHandler.Logout)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	if err := router.Run(":" + port); err != nil {
		log.Fatalf("failed to start server: %v", err)
	}
}
