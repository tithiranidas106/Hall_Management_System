package main

import (
	"database/sql"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
)

// DirectoryEntry contains only information intended for the authenticated hall directory.
// Student phone numbers and email addresses are deliberately not exposed to other students.
type DirectoryEntry struct {
	Name               string `json:"name"`
	RegistrationNumber string `json:"registration_number,omitempty"`
	Department         string `json:"department,omitempty"`
	Session            string `json:"session,omitempty"`
	RoomNumber         string `json:"room_number,omitempty"`
	Role               string `json:"role"`
	Kind               string `json:"kind"`
	Phone              string `json:"phone,omitempty"`
}

type DirectoryHandler struct {
	DB *sql.DB
}

func directoryKind(role string) string {
	switch role {
	case RoleStudent:
		return "Student"
	case RoleProvost, RoleAdminDining, RoleAdminPayment, RoleAdminMaintenance:
		return "Authority"
	case RoleStaff, RoleSecurity:
		return "Staff"
	default:
		return ""
	}
}

// List returns the public directory for authenticated users. It never returns password hashes,
// email addresses, token versions, or student phone numbers.
func (h *DirectoryHandler) List(c *gin.Context) {
	rows, err := h.DB.Query(`
		SELECT name, CASE WHEN role = $1 THEN registration_number ELSE '' END, COALESCE(department, ''),
		       COALESCE(session, ''), COALESCE(room_number, ''), role,
		       CASE WHEN role = $1 THEN '' ELSE COALESCE(phone, '') END
		FROM public.users
		WHERE role IN ($1, $2, $3, $4, $5, $6, $7)
		ORDER BY CASE role
			WHEN $1 THEN 0
			WHEN $2 THEN 1
			WHEN $3 THEN 2
			WHEN $4 THEN 3
			WHEN $5 THEN 4
			WHEN $6 THEN 5
			WHEN $7 THEN 6
			ELSE 7 END,
			lower(name), registration_number`,
		RoleStudent, RoleProvost, RoleAdminMaintenance, RoleAdminDining,
		RoleAdminPayment, RoleStaff, RoleSecurity,
	)
	if err != nil {
		log.Println("directory: list query failed:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load the hall directory."})
		return
	}
	defer rows.Close()

	people := make([]DirectoryEntry, 0)
	for rows.Next() {
		var p DirectoryEntry
		if err := rows.Scan(&p.Name, &p.RegistrationNumber, &p.Department, &p.Session,
			&p.RoomNumber, &p.Role, &p.Phone); err != nil {
			log.Println("directory: could not read person:", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load the hall directory."})
			return
		}
		p.Kind = directoryKind(p.Role)
		people = append(people, p)
	}
	if err := rows.Err(); err != nil {
		log.Println("directory: list iteration failed:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load the hall directory."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"people": people, "total": len(people)})
}
