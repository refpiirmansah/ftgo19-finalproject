package config

import (
	"fmt"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	Port           string
	DSN            string
	JWTSecret      string
	InternalAPIKey string
}

func Load() Config {
	_ = godotenv.Load()
	port := getEnv("PORT", "8082")
	dsn := fmt.Sprintf(
		"host=%s user=%s password=%s dbname=%s port=%s sslmode=%s TimeZone=Asia/Jakarta",
		getEnv("DB_HOST", "localhost"),
		getEnv("DB_USER", "postgres"),
		getEnv("DB_PASSWORD", "root123"),
		getEnv("DB_NAME", "db_equipment"),
		getEnv("DB_PORT", "5432"),
		getEnv("DB_SSLMODE", "disable"),
	)
	return Config{
		Port:           port,
		DSN:            dsn,
		JWTSecret:      getEnv("JWT_SECRET", "Secret-jwt-key-sadudu-2026"),
		InternalAPIKey: getEnv("INTERNAL_API_KEY", "medrent-api-key-Des2026"),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
