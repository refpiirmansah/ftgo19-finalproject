package models

type RegisterHospitalRequest struct {
	Name          string `json:"name" binding:"required"`
	Email         string `json:"email" binding:"required,email"`
	Password      string `json:"password" binding:"required,min=8"`
	HospitalName  string `json:"hospital_name" binding:"required"`
	LicenseNumber string `json:"license_number" binding:"required"`
	HospitalEmail string `json:"hospital_email" binding:"required,email"`
	Address       string `json:"address" binding:"required"`
	Phone         string `json:"phone"`
	City          string `json:"city"`
	RoleID        int    `json:"role_id"`
}

type RegisterHospitalResponse struct {
	UserID     string `json:"user_id"`
	HospitalID string `json:"hospital_id"`
}

type LoginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=8"`
}

type LoginResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

type RefreshTokenRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

type LogoutRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}
