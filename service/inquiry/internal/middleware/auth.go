package middleware

import (
	"crypto/subtle"
	"inquiry-service/internal/domain"
	"net/http"
	"strings"

	"github.com/golang-jwt/jwt/v5"
	"github.com/labstack/echo/v5"
)

const authUserKey = "auth_user"

type jwtCalims struct {
	UserID       string `json:"user_id"`
	Role         string `json:"role"`
	HospitalID   string `json:"hospital_id"`
	HospitalName string `json:"hospital_name"`
	Email        string `json:"email"`
	IsVerified   bool   `json:"is_verified"`
	jwt.RegisteredClaims
}

func JWTAuth(jwtSecret string) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			authHeader := c.Request().Header.Get("Authorization")
			parts := strings.SplitN(authHeader, " ", 2)
			if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer"){
				return c.JSON(http.StatusUnauthorized, map[string]string{
					"error": "missing or invalid authorization header",
				})
			}

			claims := &jwtCalims{}
			token, err := jwt.ParseWithClaims(parts[1], claims, func (t * jwt.Token) (any, error) {
				if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
					return nil, domain.ErrUnauthorized
				}
				return []byte(jwtSecret), nil
			})
			if err != nil || !token.Valid || claims.UserID == "" || claims.Role == "" {
				return c.JSON(http.StatusUnauthorized, map[string]string{
					"error": "invalid or expired token",
				})
			}

			c.Set(authUserKey, domain.AuthUser{
				UserID: claims.UserID,
				Role: claims.Role,
				HospitalID: claims.HospitalID,
				HospitalName: claims.HospitalName,
				Email: claims.Email,
				IsVerified: claims.IsVerified,
			})

			return next(c)
		}
	}
}

func InternalAPIKey(apiKey string) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			got := c.Request().Header.Get("X-Internal-API-Key")
			if apiKey == "" || subtle.ConstantTimeCompare([]byte(got), []byte(apiKey)) != 1 {
				return c.JSON(http.StatusUnauthorized, map[string]string{
					"error": "invalid internal api key",
				})
			}

			return next(c)
		}
	}
}

func GetAuthUser(c *echo.Context) (domain.AuthUser, bool) {
	user, ok := c.Get(authUserKey).(domain.AuthUser)
	return user, ok
}