package usecase

import (
	models "auth/internal/domain"
	"auth/internal/repository"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

type UserService struct {
	Repo *repository.UserRepository
}

func NewUserService(repo *repository.UserRepository) *UserService {
	return &UserService{Repo: repo}
}

func (s *UserService) GetAllUsers() ([]models.User, error) {
	return s.Repo.GetAllUsers()
}

func (s *UserService) RegisterHospital(req *models.RegisterHospitalRequest) (models.RegisterHospitalResponse, error) {
	// hashed password
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return models.RegisterHospitalResponse{}, fmt.Errorf("uc.RegisterHospital hash password: %w", err)
	}

	user := models.User{
		Email:        req.Email,
		PasswordHash: string(hashedPassword),
		RoleID:       1,
	}

	hospital := models.Hospital{
		Name:          req.Name,
		LicenseNumber: req.LicenseNumber,
		Email:         req.Email,
		Address:       req.Address,
		Phone:         req.Phone,
		City:          req.City,
	}

	res, err := s.Repo.RegisterHospital(user, hospital)
	if err != nil {
		return models.RegisterHospitalResponse{}, fmt.Errorf("uc.RegisterHospital: %w", err)
	}
	return res, nil
}

func (s *UserService) Login(req *models.LoginRequest, deviceInfo string) (models.LoginResponse, error) {
	user, hospital, err := s.Repo.Login(req.Email)
	if err != nil {
		return models.LoginResponse{}, fmt.Errorf("uc.Login repo: %w", err)
	}

	err = bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password))
	if err != nil {
		return models.LoginResponse{}, fmt.Errorf("uc.Login compare password: %w", err)
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub":  user.ID,
		"role": user.RoleID,
		"exp":  time.Now().Add(time.Minute * 15).Unix(),
	})

	if user.RoleID == 1 && hospital.ID != "" {
		token.Claims.(jwt.MapClaims)["hospital_id"] = hospital.ID
	}

	tokenString, err := token.SignedString([]byte(os.Getenv("JWT_SECRET")))
	if err != nil {
		return models.LoginResponse{}, fmt.Errorf("uc.Login sign token: %w", err)
	}

	rawBytes := make([]byte, 32)
	if _, err := rand.Read(rawBytes); err != nil {
		return models.LoginResponse{}, fmt.Errorf("uc.Login generate refresh token: %w", err)
	}
	refreshToken := hex.EncodeToString(rawBytes)
	hash := sha256.Sum256([]byte(refreshToken))
	refreshTokenHash := hex.EncodeToString(hash[:])

	err = s.Repo.SaveRefreshToken(models.RefreshToken{
		UserID:     user.ID,
		TokenHash:  refreshTokenHash,
		DeviceInfo: deviceInfo,
		ExpiresAt:  time.Now().Add(time.Hour * 24 * 7),
	})
	if err != nil {
		return models.LoginResponse{}, fmt.Errorf("uc.Login save refresh token: %w", err)
	}

	return models.LoginResponse{
		AccessToken:  tokenString,
		RefreshToken: refreshToken,
	}, nil
}

func (s *UserService) RefreshToken(req *models.RefreshTokenRequest, deviceInfo string) (models.LoginResponse, error) {
	hash := sha256.Sum256([]byte(req.RefreshToken))
	tokenHash := hex.EncodeToString(hash[:])

	rt, err := s.Repo.FindRefreshToken(tokenHash)
	if err != nil {
		return models.LoginResponse{}, fmt.Errorf("uc.RefreshToken find: %w", err)
	}
	if !rt.RevokedAt.IsZero() {
		return models.LoginResponse{}, fmt.Errorf("uc.RefreshToken: token sudah dicabut")
	}
	if time.Now().After(rt.ExpiresAt) {
		return models.LoginResponse{}, fmt.Errorf("uc.RefreshToken: token sudah expired")
	}

	user, hospital, err := s.Repo.GetUserByID(rt.UserID)
	if err != nil {
		return models.LoginResponse{}, fmt.Errorf("uc.RefreshToken get user: %w", err)
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub":  user.ID,
		"role": user.RoleID,
		"exp":  time.Now().Add(time.Minute * 15).Unix(),
	})
	if user.RoleID == 1 && hospital.ID != "" {
		token.Claims.(jwt.MapClaims)["hospital_id"] = hospital.ID
	}

	accessToken, err := token.SignedString([]byte(os.Getenv("JWT_SECRET")))
	if err != nil {
		return models.LoginResponse{}, fmt.Errorf("uc.RefreshToken sign token: %w", err)
	}

	if err := s.Repo.RevokeRefreshToken(tokenHash); err != nil {
		return models.LoginResponse{}, fmt.Errorf("uc.RefreshToken revoke old: %w", err)
	}

	rawBytes := make([]byte, 32)
	if _, err := rand.Read(rawBytes); err != nil {
		return models.LoginResponse{}, fmt.Errorf("uc.RefreshToken generate new: %w", err)
	}
	newRefreshToken := hex.EncodeToString(rawBytes)
	newHash := sha256.Sum256([]byte(newRefreshToken))
	newRefreshTokenHash := hex.EncodeToString(newHash[:])

	err = s.Repo.SaveRefreshToken(models.RefreshToken{
		UserID:     user.ID,
		TokenHash:  newRefreshTokenHash,
		DeviceInfo: deviceInfo,
		ExpiresAt:  time.Now().Add(time.Hour * 24 * 7),
	})
	if err != nil {
		return models.LoginResponse{}, fmt.Errorf("uc.RefreshToken save new: %w", err)
	}

	return models.LoginResponse{
		AccessToken:  accessToken,
		RefreshToken: newRefreshToken,
	}, nil
}

func (s *UserService) Logout(req *models.LogoutRequest) error {
	hash := sha256.Sum256([]byte(req.RefreshToken))
	tokenHash := hex.EncodeToString(hash[:])

	if err := s.Repo.RevokeRefreshToken(tokenHash); err != nil {
		return fmt.Errorf("uc.Logout revoke: %w", err)
	}
	return nil
}
