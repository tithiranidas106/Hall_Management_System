package main

import (
	"database/sql"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

type AuthHandler struct {
	DB *sql.DB
}

type RegisterRequest struct {
	Name               string `json:"name" binding:"required"`
	RegistrationNumber string `json:"registration_number" binding:"required"`
	RoomNumber         string `json:"room_number" binding:"required"`
	Phone              string `json:"phone" binding:"required"`
	Email              string `json:"email" binding:"required,email"`
	Department         string `json:"department" binding:"required"`
	Session            string `json:"session" binding:"required"`
	Password           string `json:"password" binding:"required,min=8"`
	ConfirmPassword    string `json:"confirm_password" binding:"required"`
}

func (h *AuthHandler) Register(c *gin.Context) {
	var req RegisterRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Please fill in all fields correctly. Password must be at least 8 characters.",
		})
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	req.RegistrationNumber = strings.TrimSpace(req.RegistrationNumber)
	req.RoomNumber = strings.TrimSpace(req.RoomNumber)
	req.Phone = strings.TrimSpace(req.Phone)
	req.Email = strings.TrimSpace(req.Email)
	req.Department = strings.TrimSpace(req.Department)
	req.Session = strings.TrimSpace(req.Session)

	if req.Name == "" || req.RegistrationNumber == "" ||
		req.RoomNumber == "" || req.Phone == "" ||
		req.Email == "" || req.Department == "" || req.Session == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Please fill in every field.",
		})
		return
	}

	if req.Password != req.ConfirmPassword {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Passwords do not match.",
		})
		return
	}

	hashedPassword, err := bcrypt.GenerateFromPassword(
		[]byte(req.Password),
		bcrypt.DefaultCost,
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Could not secure password.",
		})
		return
	}

	var userID int64

	err = h.DB.QueryRow(
		`INSERT INTO public.users
		(name, registration_number, room_number, phone, email,
		 department, session, password_hash, role)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'student')
		RETURNING id`,
		req.Name,
		req.RegistrationNumber,
		req.RoomNumber,
		req.Phone,
		req.Email,
		req.Department,
		req.Session,
		string(hashedPassword),
	).Scan(&userID)

	if err != nil {
		c.JSON(http.StatusConflict, gin.H{
			"error": "Registration failed. Email or registration number may already exist. Check the database constraints.",
		})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "Registration successful!",
		"user_id": userID,
	})
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req struct {
		ID       string `json:"registration_number" binding:"required"`
		Password string `json:"password" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Registration number and password are required",
		})
		return
	}

	var (
		userID       int64
		name         string
		email        string
		passwordHash string
		role         string
	)

	err := h.DB.QueryRow(
		`SELECT id, name, email, password_hash, role
		 FROM public.users
		 WHERE registration_number = $1`,
		strings.TrimSpace(req.ID),
	).Scan(&userID, &name, &email, &passwordHash, &role)

	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "Invalid ID or password",
		})
		return
	}

	if err := bcrypt.CompareHashAndPassword(
		[]byte(passwordHash), []byte(req.Password),
	); err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "Invalid ID or password",
		})
		return
	}

	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "JWT secret is not configured",
		})
		return
	}

	claims := jwt.MapClaims{
		"user_id": userID,
		"email":   email,
		"role":    role,
		"exp":     time.Now().Add(24 * time.Hour).Unix(),
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

	tokenString, err := token.SignedString([]byte(secret))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Could not generate token",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Login successful!",
		"token":   tokenString,
		"user": gin.H{
			"id":    userID,
			"name":  name,
			"email": email,
			"role":  role,
		},
	})
}
