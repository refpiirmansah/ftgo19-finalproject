package repository

import (
	models "auth/internal/domain"
	"database/sql"
	"fmt"
)

type UserRepository struct {
	DB *sql.DB
}

func (r *UserRepository) GetAllUsers() ([]models.User, error) {
	rows, err := r.DB.Query("SELECT id, role_id, email FROM users")
	if err != nil {
		return nil, fmt.Errorf("repo.GetAllUsers query: %w", err)
	}
	defer rows.Close()

	users := []models.User{}
	for rows.Next() {
		var user models.User
		err := rows.Scan(&user.ID, &user.RoleID, &user.Email)
		if err != nil {
			return nil, fmt.Errorf("repo.GetAllUsers scan: %w", err)
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("repo.GetAllUsers rows: %w", err)
	}
	return users, nil
}

func (r *UserRepository) RegisterHospital(user models.User, hospital models.Hospital) (models.RegisterHospitalResponse, error) {
	tx, err := r.DB.Begin()
	if err != nil {
		return models.RegisterHospitalResponse{}, fmt.Errorf("repo.RegisterHospital begin tx: %w", err)
	}
	defer tx.Rollback()

	err = tx.QueryRow("INSERT INTO users (email, password_hash, role_id) VALUES ($1, $2, $3) RETURNING user_id", user.Email, user.PasswordHash, user.RoleID).Scan(&user.ID)
	if err != nil {
		return models.RegisterHospitalResponse{}, fmt.Errorf("repo.RegisterHospital insert users: %w", err)
	}

	err = tx.QueryRow("INSERT INTO hospitals (user_id, name, license_number, email, address, phone, city) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING hospital_id", user.ID, hospital.Name, hospital.LicenseNumber, hospital.Email, hospital.Address, hospital.Phone, hospital.City).Scan(&hospital.ID)
	if err != nil {
		return models.RegisterHospitalResponse{}, fmt.Errorf("repo.RegisterHospital insert hospitals: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return models.RegisterHospitalResponse{}, fmt.Errorf("repo.RegisterHospital commit tx: %w", err)
	}

	return models.RegisterHospitalResponse{UserID: user.ID, HospitalID: hospital.ID}, nil
}

func (r *UserRepository) Login(email string) (models.User, models.Hospital, error) {
	var user models.User
	var hospital models.Hospital
	err := r.DB.QueryRow(`SELECT
			u.user_id, u.role_id, u.email, u.password_hash, COALESCE(h.hospital_id::text, '')
			FROM users u
			LEFT JOIN hospitals h ON h.user_id = u.user_id
			WHERE u.email = $1;`, email).Scan(&user.ID, &user.RoleID, &user.Email, &user.PasswordHash, &hospital.ID)
	if err != nil {
		return models.User{}, models.Hospital{}, fmt.Errorf("repo.Login query: %w", err)
	}
	return user, hospital, nil
}

func (r *UserRepository) SaveRefreshToken(rt models.RefreshToken) error {
	_, err := r.DB.Exec(
		`INSERT INTO refresh_tokens (user_id, token_hash, device_info, expires_at)
		 VALUES ($1, $2, $3, $4)`,
		rt.UserID, rt.TokenHash, rt.DeviceInfo, rt.ExpiresAt,
	)
	if err != nil {
		return fmt.Errorf("repo.SaveRefreshToken insert: %w", err)
	}
	return nil
}

func (r *UserRepository) FindRefreshToken(tokenHash string) (models.RefreshToken, error) {
	var rt models.RefreshToken
	var revokedAt sql.NullTime
	err := r.DB.QueryRow(
		`SELECT refresh_token_id, user_id, token_hash, expires_at, revoked_at
		 FROM refresh_tokens
		 WHERE token_hash = $1`,
		tokenHash,
	).Scan(&rt.ID, &rt.UserID, &rt.TokenHash, &rt.ExpiresAt, &revokedAt)
	if err != nil {
		return models.RefreshToken{}, fmt.Errorf("repo.FindRefreshToken query: %w", err)
	}
	if revokedAt.Valid {
		rt.RevokedAt = revokedAt.Time
	}
	return rt, nil
}

func (r *UserRepository) RevokeRefreshToken(tokenHash string) error {
	_, err := r.DB.Exec(
		`UPDATE refresh_tokens
		 SET revoked_at = NOW()
		 WHERE token_hash = $1 AND revoked_at IS NULL`,
		tokenHash,
	)
	if err != nil {
		return fmt.Errorf("repo.RevokeRefreshToken update: %w", err)
	}
	return nil
}

func (r *UserRepository) GetUserByID(userID string) (models.User, models.Hospital, error) {
	var user models.User
	var hospital models.Hospital
	err := r.DB.QueryRow(`SELECT
			u.user_id, u.role_id, u.email, u.password_hash, COALESCE(h.hospital_id::text, '')
			FROM users u
			LEFT JOIN hospitals h ON h.user_id = u.user_id
			WHERE u.user_id = $1;`, userID).Scan(&user.ID, &user.RoleID, &user.Email, &user.PasswordHash, &hospital.ID)
	if err != nil {
		return models.User{}, models.Hospital{}, fmt.Errorf("repo.GetUserByID query: %w", err)
	}
	return user, hospital, nil
}
