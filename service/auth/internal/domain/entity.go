package models

import (
	"time"
)

type Role struct {
	ID          string    `json:"role_id"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

func (Role) TableName() string {
	return "roles"
}

type User struct {
	ID           string    `json:"user_id"`
	RoleID       int16     `json:"role_id"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"password_hash"`
	IsActive     bool      `json:"is_active"`
	LastLoginAt  time.Time `json:"last_login_at,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	DeletedAt    time.Time `json:"deleted_at,omitempty"`
}

func (User) TableName() string {
	return "users"
}

type RefreshToken struct {
	ID         string    `json:"refresh_token_id"`
	UserID     string    `json:"user_id"`
	TokenHash  string    `json:"token_hash"`
	DeviceInfo string    `json:"device_info,omitempty"`
	ExpiresAt  time.Time `json:"expires_at"`
	RevokedAt  time.Time `json:"revoked_at,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

func (RefreshToken) TableName() string {
	return "refresh_tokens"
}

type Hospital struct {
	ID                 string    `json:"hospital_id"`
	UserID             string    `json:"user_id"`
	Name               string    `json:"name"`
	LicenseNumber      string    `json:"license_number"`
	Email              string    `json:"email"`
	Phone              string    `json:"phone,omitempty"`
	Address            string    `json:"address"`
	City               string    `json:"city,omitempty"`
	VerificationStatus string    `json:"verification_status"`
	VerifiedBy         string    `json:"verified_by,omitempty"`
	VerifiedAt         time.Time `json:"verified_at,omitempty"`
	RejectionReason    string    `json:"rejection_reason,omitempty"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

func (Hospital) TableName() string {
	return "hospitals"
}

type VendorProfile struct {
	ID           string    `json:"vendor_profile_id"`
	UserID       string    `json:"user_id"`
	FullName     string    `json:"full_name"`
	EmployeeCode string    `json:"employee_code,omitempty"`
	Department   string    `json:"department,omitempty"`
	Phone        string    `json:"phone,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func (VendorProfile) TableName() string {
	return "vendor_profiles"
}
