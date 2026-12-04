package main

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
)

type PeopleHandler struct {
	DB *sql.DB
}

// CreatePersonnelRequest deliberately accepts only personnel roles. The server validates
// the role against an allowlist; clients cannot create students or additional Provosts here.
type CreatePersonnelRequest struct {
	Name               string `json:"name"`
	RegistrationNumber string `json:"registration_number"`
	Phone              string `json:"phone"`
	Email              string `json:"email"`
	Role               string `json:"role"`
	Password           string `json:"password"`
	ConfirmPassword    string `json:"confirm_password"`
}

type PersonnelAccount struct {
	ID                 int64     `json:"id"`
	Name               string    `json:"name"`
	RegistrationNumber string    `json:"registration_number"`
	Phone              string    `json:"phone"`
	Email              string    `json:"email"`
	Role               string    `json:"role"`
	CreatedAt          time.Time `json:"created_at"`
}

var personnelLoginIDRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{3,49}$`)

func cleanPersonnelRequest(req *CreatePersonnelRequest) {
	req.Name = strings.TrimSpace(req.Name)
	req.RegistrationNumber = strings.ToLower(strings.TrimSpace(req.RegistrationNumber))
	req.Phone = strings.ReplaceAll(strings.TrimSpace(req.Phone), " ", "")
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	req.Role = strings.TrimSpace(req.Role)
}

func validatePersonnelRequest(req CreatePersonnelRequest) string {
	switch {
	case req.Name == "" || req.RegistrationNumber == "" || req.Phone == "" ||
		req.Email == "" || req.Role == "" || req.Password == "" || req.ConfirmPassword == "":
		return "Please fill in every field."
	case utf8.RuneCountInString(req.Name) > maxName:
		return "Name is too long."
	case !personnelLoginIDRe.MatchString(req.RegistrationNumber):
		return "Login ID must be 4–50 characters and may contain letters, numbers, dots, underscores or hyphens."
	case !phoneRe.MatchString(req.Phone):
		return "Enter a valid phone number."
	case !validEmail(req.Email):
		return "Enter a valid email address."
	case !isAssignablePersonnelRole(req.Role):
		return "Select a valid personnel role."
	case len(req.Password) < minPassword:
		return "Password must be at least 8 characters."
	case len(req.Password) > maxPassword:
		return "Password must be at most 72 characters."
	case req.Password != req.ConfirmPassword:
		return "Passwords do not match."
	}
	return ""
}

func (h *PeopleHandler) Create(c *gin.Context) {
	// Defence in depth: this endpoint must never create accounts for a non-Provost,
	// even if it is accidentally mounted without the route middleware in the future.
	if c.GetString("role") != RoleProvost {
		c.JSON(http.StatusForbidden, gin.H{"error": "Only the Provost can create personnel accounts."})
		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)

	var req CreatePersonnelRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request."})
		return
	}

	cleanPersonnelRequest(&req)
	if message := validatePersonnelRequest(req); message != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": message})
		return
	}

	// Check case-insensitively before INSERT for a useful error message. The unique
	// constraints/indexes remain the final protection against concurrent duplicates.
	var loginExists, emailExists bool
	err := h.DB.QueryRow(
		`SELECT
		    EXISTS (SELECT 1 FROM public.users WHERE lower(registration_number) = $1),
		    EXISTS (SELECT 1 FROM public.users WHERE lower(email) = $2)`,
		req.RegistrationNumber, req.Email,
	).Scan(&loginExists, &emailExists)
	if err != nil {
		log.Println("people: duplicate check failed:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not verify account details. Please try again."})
		return
	}
	if loginExists {
		c.JSON(http.StatusConflict, gin.H{"error": "This login ID is already in use."})
		return
	}
	if emailExists {
		c.JSON(http.StatusConflict, gin.H{"error": "This email address is already in use."})
		return
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		log.Println("people: bcrypt error:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not secure the password. Please try again."})
		return
	}

	var account PersonnelAccount
	err = h.DB.QueryRow(
		`INSERT INTO public.users
		 (name, registration_number, room_number, phone, email, department, session, password_hash, role)
		 VALUES ($1, $2, '', $3, $4, '', '', $5, $6)
		 ON CONFLICT DO NOTHING
		 RETURNING id, name, registration_number, phone, email, role, created_at`,
		req.Name, req.RegistrationNumber, req.Phone, req.Email, string(passwordHash), req.Role,
	).Scan(
		&account.ID, &account.Name, &account.RegistrationNumber, &account.Phone,
		&account.Email, &account.Role, &account.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		c.JSON(http.StatusConflict, gin.H{"error": "An account with this login ID or email already exists."})
		return
	}
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			c.JSON(http.StatusConflict, gin.H{"error": "An account with this login ID or email already exists."})
			return
		}
		log.Println("people: account creation failed:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not create the account. Please try again."})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "Personnel account created successfully.",
		"person":  account,
	})
}

func (h *PeopleHandler) List(c *gin.Context) {
	if c.GetString("role") != RoleProvost {
		c.JSON(http.StatusForbidden, gin.H{"error": "Only the Provost can view personnel account management."})
		return
	}

	rows, err := h.DB.Query(
		`SELECT id, name, registration_number, phone, email, role, created_at
		 FROM public.users
		 WHERE role IN ($1, $2, $3, $4, $5, $6)
		 ORDER BY CASE role
		   WHEN $1 THEN 0 WHEN $2 THEN 1 WHEN $3 THEN 2
		   WHEN $4 THEN 3 WHEN $5 THEN 4 WHEN $6 THEN 5
		   ELSE 6 END, lower(name)`,
		RoleProvost, RoleStaff, RoleSecurity, RoleAdminDining, RoleAdminPayment, RoleAdminMaintenance,
	)
	if err != nil {
		log.Println("people: list query failed:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load personnel accounts."})
		return
	}
	defer rows.Close()

	people := make([]PersonnelAccount, 0)
	for rows.Next() {
		var person PersonnelAccount
		if err := rows.Scan(
			&person.ID, &person.Name, &person.RegistrationNumber,
			&person.Phone, &person.Email, &person.Role, &person.CreatedAt,
		); err != nil {
			log.Println("people: could not read account:", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load personnel accounts."})
			return
		}
		people = append(people, person)
	}
	if err := rows.Err(); err != nil {
		log.Println("people: personnel list iteration failed:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load personnel accounts."})
		return
	}

	c.JSON(http.StatusOK, gin.H{"people": people})
}

// StudentDirectoryAccount is the richer student record shown only to the Provost.
type StudentDirectoryAccount struct {
	ID                 int64  `json:"id"`
	Name               string `json:"name"`
	RegistrationNumber string `json:"registration_number"`
	Phone              string `json:"phone"`
	Email              string `json:"email"`
	Department         string `json:"department"`
	Session            string `json:"session"`
	RoomNumber         string `json:"room_number"`
}

func (h *PeopleHandler) ListStudents(c *gin.Context) {
	if c.GetString("role") != RoleProvost {
		c.JSON(http.StatusForbidden, gin.H{"error": "Only the Provost can view student management."})
		return
	}

	rows, err := h.DB.Query(`
		SELECT id, name, registration_number, COALESCE(phone, ''),
		       COALESCE(email, ''), COALESCE(department, ''),
		       COALESCE(session, ''), COALESCE(room_number, '')
		FROM public.users
		WHERE role = $1
		ORDER BY lower(name), registration_number`, RoleStudent)
	if err != nil {
		log.Println("people: student list query failed:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load students."})
		return
	}
	defer rows.Close()

	students := make([]StudentDirectoryAccount, 0)
	for rows.Next() {
		var student StudentDirectoryAccount
		if err := rows.Scan(&student.ID, &student.Name, &student.RegistrationNumber,
			&student.Phone, &student.Email, &student.Department, &student.Session,
			&student.RoomNumber); err != nil {
			log.Println("people: could not read student:", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load students."})
			return
		}
		students = append(students, student)
	}
	if err := rows.Err(); err != nil {
		log.Println("people: student list iteration failed:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load students."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"students": students, "total": len(students)})
}

// registerPeopleRoutes keeps all personnel-management endpoints behind the authenticated
// Provost-only authorization middleware. secured already includes AuthRequired(db).
func registerPeopleRoutes(secured *gin.RouterGroup, handler *PeopleHandler) {
	people := secured.Group("/admin/people", RequireRoles(RoleProvost))
	people.POST("", handler.Create)
	people.GET("", handler.List)
}
