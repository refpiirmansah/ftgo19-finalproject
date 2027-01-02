package handler

import (
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	models "auth/internal/domain"
	"auth/internal/usecase"
)

type UserHandler struct {
	Service *usecase.UserService
}

func NewUserHandler(service *usecase.UserService) *UserHandler {
	return &UserHandler{Service: service}
}

func (h *UserHandler) RegisterUser(c *gin.Context) {
	var input models.RegisterHospitalRequest

	// 1. Validasi input JSON
	if err := c.ShouldBindJSON(&input); err != nil {
		if strings.Contains(err.Error(), "required") {
			c.JSON(http.StatusBadRequest, gin.H{
				"success": false,
				"message": "lengkapi data diri anda",
				"data":    nil,
			})
			return
		}

		if strings.Contains(err.Error(), "validation for 'Email'") {
			c.JSON(http.StatusBadRequest, gin.H{
				"success": false,
				"message": "gunakan format email dengan benar",
				"data":    nil,
			})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}

	res, err := h.Service.RegisterHospital(&input)
	// fmt.Println("res: ", res.UserID)
	// fmt.Println("res: ", res.HospitalID)
	// fmt.Printf("input: ", input)
	if err != nil {
		if strings.Contains(err.Error(), "Duplicate entry") || strings.Contains(err.Error(), "duplicate key") {
			log.Printf("[ERROR] %s %s: %v", c.Request.Method, c.FullPath(), err)
			c.JSON(http.StatusBadRequest, gin.H{
				"success": false,
				"message": "email sudah terdaftar",
				"data":    nil,
			})
			return
		}
		log.Printf("[ERROR] %s %s: %v", c.Request.Method, c.FullPath(), err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": "gagal register user",
		})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"success": true,
		"message": "berhasil register",
		"data": gin.H{
			"user_id":     res.UserID,
			"hospital_id": res.HospitalID,
		},
	})
}

// api publik
func (h *UserHandler) GetAllUsers(c *gin.Context) {
	users, err := h.Service.GetAllUsers()
	if err != nil {
		log.Printf("[ERROR] %s %s: %v", c.Request.Method, c.FullPath(), err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": "gagal mengambil data user",
		})
		return
	}
	c.JSON(http.StatusOK, users)
}

func (h *UserHandler) Login(c *gin.Context) {
	var input models.LoginRequest

	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "invalid request",
			"data":    nil,
		})
		return
	}

	res, err := h.Service.Login(&input, c.GetHeader("User-Agent"))
	if err != nil {
		log.Printf("[ERROR] %s %s: %v", c.Request.Method, c.FullPath(), err)
		c.JSON(http.StatusUnauthorized, gin.H{
			"success": false,
			"message": "email atau password salah",
			"data":    nil,
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "login berhasil",
		"data":    res,
	})
}

func (h *UserHandler) RefreshToken(c *gin.Context) {
	var input models.RefreshTokenRequest

	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "refresh token wajib diisi",
			"data":    nil,
		})
		return
	}

	res, err := h.Service.RefreshToken(&input, c.GetHeader("User-Agent"))
	if err != nil {
		log.Printf("[ERROR] %s %s: %v", c.Request.Method, c.FullPath(), err)
		c.JSON(http.StatusUnauthorized, gin.H{
			"success": false,
			"message": "refresh token tidak valid atau sudah expired",
			"data":    nil,
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "token berhasil diperbarui",
		"data":    res,
	})
}

func (h *UserHandler) Logout(c *gin.Context) {
	var input models.LogoutRequest

	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "refresh token wajib diisi",
			"data":    nil,
		})
		return
	}

	if err := h.Service.Logout(&input); err != nil {
		log.Printf("[ERROR] %s %s: %v", c.Request.Method, c.FullPath(), err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": "gagal logout",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "logout berhasil",
	})
}
