package main

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
)

const minJWTSecretLength = 32

type AuthHandler struct {
	DB *sql.DB
}

// RegisterRequest has no role field on purpose: the server always creates a student.
type RegisterRequest struct {
	Name               string `json:"name"`
	RegistrationNumber string `json:"registration_number"`
	RoomNumber         string `json:"room_number"`
	Phone              string `json:"phone"`
	Email              string `json:"email"`
	Department         string `json:"department"`
	Session            string `json:"session"`
	Password           string `json:"password"`
	ConfirmPassword    string `json:"confirm_password"`
}

// dummyHash is compared against when the login ID does not exist, so that
// "unknown ID" and "wrong password" take the same time.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("hallease-dummy-password"), bcrypt.DefaultCost)

// jwtSecret returns the signing secret from the environment (never hard-coded).
func jwtSecret() ([]byte, error) {
	s := os.Getenv("JWT_SECRET")
	if len(s) < minJWTSecretLength {
		return nil, errors.New("JWT_SECRET is missing or shorter than 32 characters")
	}
	return []byte(s), nil
}

// tokenVersion is users.token_version; changing a password raises it and so invalidates old tokens.
func makeToken(userID int64, role string, tokenVersion int) (string, error) {
	secret, err := jwtSecret()
	if err != nil {
		return "", err
	}
	now := time.Now()
	return jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"user_id": userID,
		"role":    role,
		"tv":      tokenVersion,
		"iat":     now.Unix(),
		"exp":     now.Add(24 * time.Hour).Unix(),
	}).SignedString(secret)
}

func (h *AuthHandler) Register(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)

	var req RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request."})
		return
	}

	cleanRegisterRequest(&req)
	if msg := validateRegisterRequest(&req); msg != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": msg})
		return
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		log.Println("register: bcrypt error:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not create the account. Please try again."})
		return
	}

	// The role is fixed here. Nothing from the request can change it.
	var userID int64
	err = h.DB.QueryRow(
		`INSERT INTO public.users
		 (name, registration_number, room_number, phone, email,
		  department, session, password_hash, role)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		 RETURNING id`,
		req.Name, req.RegistrationNumber, req.RoomNumber, req.Phone, req.Email,
		req.Department, req.Session, string(hashedPassword), RoleStudent,
	).Scan(&userID)

	if err != nil {
		// The unique constraints decide, so two simultaneous requests cannot both succeed.
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			info := strings.ToLower(pgErr.ConstraintName + " " + pgErr.Detail)
			msg := "This account already exists."
			if strings.Contains(info, "email") {
				msg = "This email is already registered."
			} else if strings.Contains(info, "registration") {
				msg = "This registration number is already registered."
			}
			c.JSON(http.StatusConflict, gin.H{"error": msg})
			return
		}
		log.Println("register: database error:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not create the account. Please try again."})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "Registration successful!",
		"user_id": userID,
	})
}

func (h *AuthHandler) Login(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)

	var req struct {
		ID       string `json:"registration_number"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Registration number and password are required."})
		return
	}
	req.ID = strings.TrimSpace(req.ID)
	if req.ID == "" || req.Password == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Registration number and password are required."})
		return
	}

	var (
		userID                                 int64
		name, email, passwordHash, role, regNo string
		tokenVersion                           int
		roomNumber, phone, department, session string
	)
	err := h.DB.QueryRow(
		`SELECT id, name, email, password_hash, role, registration_number,
		        COALESCE(room_number, ''), phone, COALESCE(department, ''), COALESCE(session, ''), token_version
		 FROM public.users
		 WHERE registration_number = $1`,
		req.ID,
	).Scan(&userID, &name, &email, &passwordHash, &role, &regNo, &roomNumber, &phone, &department, &session, &tokenVersion)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(req.Password)) // same cost as a real check
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid ID or password."})
		return
	case err != nil:
		log.Println("login: database error:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Login failed. Please try again."})
		return
	}

	if bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(req.Password)) != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid ID or password."})
		return
	}

	tokenString, err := makeToken(userID, role, tokenVersion)
	if err != nil {
		log.Println("login: could not create token:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Login is not available right now."})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Login successful!",
		"token":   tokenString,
		"user": gin.H{
			"id":                  userID,
			"name":                name,
			"email":               email,
			"role":                role,
			"registration_number": regNo,
			"room_number":         roomNumber,
			"phone":               phone,
			"department":          department,
			"session":             session,
		},
	})
}

// Me returns the account that owns the token (GET /api/me). The data comes from the database.
func (h *AuthHandler) Me(c *gin.Context) {
	var name, email, role, regNo, room, phone, dept, session string
	err := h.DB.QueryRow(
		`SELECT name, email, role, registration_number,
		        COALESCE(room_number, ''), phone, COALESCE(department, ''), COALESCE(session, '')
		 FROM public.users WHERE id = $1`,
		c.GetInt64("user_id"),
	).Scan(&name, &email, &role, &regNo, &room, &phone, &dept, &session)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "User not found."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": gin.H{
		"id": c.GetInt64("user_id"), "name": name, "email": email, "role": role,
		"registration_number": regNo, "room_number": room, "phone": phone,
		"department": dept, "session": session,
	}})
}
