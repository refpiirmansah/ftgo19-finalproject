package main

import (
	"fmt"
	"log"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/joho/godotenv"

	"service-rental/internal/client"
	"service-rental/internal/domain"
)

// Mencetak token percobaan untuk tiap peran.
func main() {
	_ = godotenv.Load()
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		log.Fatal("JWT_SECRET belum diisi di .env")
	}
	users := []domain.User{
		{ID: "33333333-3333-4333-8333-333333333333", Role: domain.RoleHospital, HospitalID: client.MockHospitalID},
		{ID: "44444444-4444-4444-8444-444444444444", Role: domain.RoleStaff},
		{ID: "55555555-5555-4555-8555-555555555555", Role: domain.RoleAdmin},
	}
	for _, u := range users {
		t, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
			"user_id": u.ID, "role": u.Role, "hospital_id": u.HospitalID,
			"exp": time.Now().Add(24 * time.Hour).Unix(),
		}).SignedString([]byte(secret))
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("%s:\n%s\n\n", u.Role, t)
	}
}
