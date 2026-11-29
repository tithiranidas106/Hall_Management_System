package main

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

// Limits of public.complaints (see schema.sql).
const (
	maxComplaintSubject  = 80
	maxComplaintLocation = 60
	maxComplaintText     = 2000 // description and admin response
)

// The categories offered by the complaint form, and the three statuses of a complaint.
// The server is the final judge, whatever the browser sends.
var complaintCategories = []string{"Maintenance", "Electricity", "Water", "Dining", "Cleanliness", "Security", "Other"}
var complaintStatuses = []string{"Pending", "Open", "Resolved"}

// canonicalStatus maps any spelling of a status ("pending", " OPEN ", "Resolved") onto the stored
// value, or "" when it is not one of the three.
func canonicalStatus(v string) string {
	v = strings.TrimSpace(v)
	for _, status := range complaintStatuses {
		if strings.EqualFold(v, status) {
			return status
		}
	}
	return ""
}

// statusMoveAllowed: a complaint moves Pending -> Open -> Resolved, one step at a time, and only forward.
// Setting the status it already has is accepted (nothing changes).
func statusMoveAllowed(from, to string) bool {
	return from == to ||
		(from == "Pending" && to == "Open") ||
		(from == "Open" && to == "Resolved")
}

func inList(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

type ComplaintHandler struct {
	DB *sql.DB
}

// CreateComplaintRequest is the body of POST /api/complaints. The student is never read from the
// body: it comes from the login token.
type CreateComplaintRequest struct {
	Category    string `json:"category"`
	Subject     string `json:"subject"`
	Location    string `json:"location"`
	Description string `json:"description"`
}

type Complaint struct {
	ID             int64      `json:"id"`
	Category       string     `json:"category"`
	Subject        string     `json:"subject"`
	Location       string     `json:"location"`
	Description    string     `json:"description"`
	Status         string     `json:"status"`
	Response       string     `json:"response"`
	RespondedBy    string     `json:"responded_by"` // name of the admin who wrote the response
	RespondedAt    *time.Time `json:"responded_at"`
	StudentName    string     `json:"student_name"`
	StudentRoom    string     `json:"student_room"`
	AssignedTo     *int64     `json:"assigned_to"`      // Staff user id, null while unassigned
	AssignedToName string     `json:"assigned_to_name"` // "" while unassigned
	AssignedBy     string     `json:"assigned_by"`      // name of the admin who made the last (re)assignment
	AssignedAt     *time.Time `json:"assigned_at"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// complaintColumns is used by every query. Names come from users with JOINs (s = student, r = admin).
// Use it with:  FROM <complaints or a CTE> c
//
//	LEFT JOIN public.users s ON s.id = c.student_id
//	LEFT JOIN public.users r ON r.id = c.responded_by  (and a, ab: see complaintJoins)
const complaintColumns = `c.id, c.category, c.subject, c.location, c.description, c.status,
	c.admin_response, COALESCE(r.name, ''), c.responded_at,
	COALESCE(s.name, 'Former student'), COALESCE(s.room_number, ''), c.created_at, c.updated_at,
	c.assigned_to, COALESCE(a.name, ''), COALESCE(ab.name, ''), c.assigned_at`

const complaintJoins = `LEFT JOIN public.users s ON s.id = c.student_id
	LEFT JOIN public.users r ON r.id = c.responded_by
	LEFT JOIN public.users a ON a.id = c.assigned_to
	LEFT JOIN public.users ab ON ab.id = c.assigned_by`

func scanComplaint(s rowScanner) (Complaint, error) {
	var c Complaint
	var at, assignedAt sql.NullTime
	var assignedTo sql.NullInt64
	err := s.Scan(&c.ID, &c.Category, &c.Subject, &c.Location, &c.Description, &c.Status,
		&c.Response, &c.RespondedBy, &at, &c.StudentName, &c.StudentRoom, &c.CreatedAt, &c.UpdatedAt,
		&assignedTo, &c.AssignedToName, &c.AssignedBy, &assignedAt)
	if at.Valid {
		t := at.Time
		c.RespondedAt = &t
	}
	if assignedTo.Valid {
		c.AssignedTo = &assignedTo.Int64
	}
	if assignedAt.Valid {
		t := assignedAt.Time
		c.AssignedAt = &t
	}
	return c, err
}

func cleanComplaintRequest(r *CreateComplaintRequest) {
	r.Category = strings.TrimSpace(r.Category)
	r.Subject = strings.TrimSpace(r.Subject)
	r.Location = strings.TrimSpace(r.Location)
	r.Description = strings.TrimSpace(r.Description)
}

// validateComplaintRequest returns a readable message for the first problem, or "".
// Call cleanComplaintRequest first.
func validateComplaintRequest(r CreateComplaintRequest) string {
	switch {
	case r.Category == "":
		return "Category is required."
	case !inList(complaintCategories, r.Category):
		return "Select a valid category."
	case r.Subject == "":
		return "Subject is required."
	case r.Description == "":
		return "Details are required."
	case utf8.RuneCountInString(r.Subject) > maxComplaintSubject:
		return "Subject must be at most 80 characters."
	case utf8.RuneCountInString(r.Location) > maxComplaintLocation:
		return "Location must be at most 60 characters."
	case utf8.RuneCountInString(r.Description) > maxComplaintText:
		return "Details must be at most 2000 characters."
	}
	return ""
}

func hasRole(c *gin.Context, roles ...string) bool {
	return inList(roles, c.GetString("role"))
}

// Create: POST /api/complaints (students only). New complaints always start as Pending.
func (h *ComplaintHandler) Create(c *gin.Context) {
	if !hasRole(c, RoleStudent) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Only students can submit complaints."})
		return
	}
	userID := c.GetInt64("user_id") // from the verified JWT, never from the request body
	if userID <= 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Please log in."})
		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	var req CreateComplaintRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request."})
		return
	}
	cleanComplaintRequest(&req)
	if message := validateComplaintRequest(req); message != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": message})
		return
	}

	complaint, err := scanComplaint(h.DB.QueryRow(
		`WITH ins AS (
		     INSERT INTO public.complaints (student_id, category, subject, location, description)
		     VALUES ($1, $2, $3, $4, $5)
		     RETURNING *
		 )
		 SELECT `+complaintColumns+` FROM ins c `+complaintJoins,
		userID, req.Category, req.Subject, req.Location, req.Description,
	))
	if err != nil {
		log.Println("complaints: create failed:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not submit the complaint. Please try again."})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"message": "Complaint submitted.", "complaint": complaint})
}

// sendList runs the complaint SELECT with an optional WHERE and sends the JSON list.
func (h *ComplaintHandler) sendList(c *gin.Context, where string, args ...any) {
	rows, err := h.DB.Query(
		`SELECT `+complaintColumns+` FROM public.complaints c `+complaintJoins+` `+where+
			` ORDER BY c.created_at DESC, c.id DESC`, args...)
	if err != nil {
		log.Println("complaints: list query failed:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load complaints."})
		return
	}
	defer rows.Close()

	complaints := make([]Complaint, 0)
	for rows.Next() {
		item, err := scanComplaint(rows)
		if err != nil {
			log.Println("complaints: could not read complaint:", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load complaints."})
			return
		}
		complaints = append(complaints, item)
	}
	if err := rows.Err(); err != nil {
		log.Println("complaints: list iteration failed:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load complaints."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"complaints": complaints, "total": len(complaints)})
}

// ListMine: GET /api/complaints/my (students). Only the logged-in student's own complaints.
func (h *ComplaintHandler) ListMine(c *gin.Context) {
	if !hasRole(c, RoleStudent) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Only students have their own complaints."})
		return
	}
	userID := c.GetInt64("user_id")
	if userID <= 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Please log in."})
		return
	}
	h.sendList(c, `WHERE c.student_id = $1`, userID)
}

// ListAll: GET /api/admin/complaints (Provost, Maintenance Admin). Every complaint.
func (h *ComplaintHandler) ListAll(c *gin.Context) {
	if !hasRole(c, MaintenanceRoles...) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Only the Provost or Maintenance Admin can view all complaints."})
		return
	}
	h.sendList(c, "")
}

// parseComplaintID reads :id and answers 400 itself when it is not a positive number.
func parseComplaintID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid complaint ID."})
		return 0, false
	}
	return id, true
}

// Assignee is one registered Staff account that a complaint can be assigned to.
type Assignee struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// AssignRequest is the body of PUT /api/admin/complaints/:id/assign.
type AssignRequest struct {
	StaffID int64 `json:"staff_id"`
}

// StaffStatusRequest is the body of PUT /api/staff/complaints/:id/status.
type StaffStatusRequest struct {
	Status string `json:"status"`
}

// Assignees: GET /api/admin/complaint-assignees (Provost, Maintenance Admin). Every account with the Staff role.
func (h *ComplaintHandler) Assignees(c *gin.Context) {
	if !hasRole(c, MaintenanceRoles...) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Only the Provost or Maintenance Admin can assign complaints."})
		return
	}
	rows, err := h.DB.Query(`SELECT id, name FROM public.users WHERE role = $1 ORDER BY name, id`, RoleStaff)
	if err != nil {
		log.Println("complaints: assignee query failed:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load staff."})
		return
	}
	defer rows.Close()
	staff := make([]Assignee, 0)
	for rows.Next() {
		var a Assignee
		if err := rows.Scan(&a.ID, &a.Name); err != nil {
			log.Println("complaints: could not read staff:", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load staff."})
			return
		}
		staff = append(staff, a)
	}
	if err := rows.Err(); err != nil {
		log.Println("complaints: assignee iteration failed:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load staff."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"staff": staff})
}

// Assign: PUT /api/admin/complaints/:id/assign (Provost, Maintenance Admin). Assigns, or reassigns, a
// complaint to a Staff account. The assignee's role is checked here on the server; the admin and the
// time come from the token and the clock. The complaint status is left as it is.
func (h *ComplaintHandler) Assign(c *gin.Context) {
	if !hasRole(c, MaintenanceRoles...) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Only the Provost or Maintenance Admin can assign complaints."})
		return
	}
	id, ok := parseComplaintID(c)
	if !ok {
		return
	}
	adminID := c.GetInt64("user_id")
	if adminID <= 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Please log in."})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	var req AssignRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.StaffID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Select a staff member."})
		return
	}

	// the target must exist and have the Staff role (checked inside the same statement as the update)
	var isStaff bool
	if err := h.DB.QueryRow(`SELECT EXISTS (SELECT 1 FROM public.users WHERE id = $1 AND role = $2)`, req.StaffID, RoleStaff).Scan(&isStaff); err != nil {
		log.Println("complaints: staff check failed:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not assign the complaint. Please try again."})
		return
	}
	if !isStaff {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Complaints can only be assigned to a registered Staff member."})
		return
	}

	complaint, err := scanComplaint(h.DB.QueryRow(
		`WITH upd AS (
		     UPDATE public.complaints
		     SET assigned_to = $1, assigned_by = $2, assigned_at = clock_timestamp(), updated_at = clock_timestamp()
		     WHERE id = $3
		       AND EXISTS (SELECT 1 FROM public.users WHERE id = $1 AND role = $4)
		     RETURNING *
		 )
		 SELECT `+complaintColumns+` FROM upd c `+complaintJoins,
		req.StaffID, adminID, id, RoleStaff,
	))
	if errors.Is(err, sql.ErrNoRows) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Complaint not found."})
		return
	}
	if err != nil {
		log.Println("complaints: assign failed:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not assign the complaint. Please try again."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Complaint assigned.", "complaint": complaint})
}

// ListAssigned: GET /api/staff/complaints/my (Staff). Only complaints assigned to the logged-in staff member.
func (h *ComplaintHandler) ListAssigned(c *gin.Context) {
	if !hasRole(c, RoleStaff) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Only staff have assigned complaints."})
		return
	}
	userID := c.GetInt64("user_id")
	if userID <= 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Please log in."})
		return
	}
	h.sendList(c, `WHERE c.assigned_to = $1`, userID)
}

// StaffStatus: PUT /api/staff/complaints/:id/status (Staff). Changes only the status, and only of a
// complaint assigned to the logged-in staff member.
func (h *ComplaintHandler) StaffStatus(c *gin.Context) {
	if !hasRole(c, RoleStaff) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Only staff can update the status of their assigned complaints."})
		return
	}
	id, ok := parseComplaintID(c)
	if !ok {
		return
	}
	staffID := c.GetInt64("user_id")
	if staffID <= 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Please log in."})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	var req StaffStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request."})
		return
	}
	status := canonicalStatus(req.Status) // "open", " OPEN " and "Open" are the same status
	if status == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Status must be Pending, Open or Resolved."})
		return
	}

	// One statement: only the assigned staff member, and only a step the workflow allows.
	complaint, err := scanComplaint(h.DB.QueryRow(
		`WITH upd AS (
		     UPDATE public.complaints SET status = $1::text, updated_at = clock_timestamp()
		     WHERE id = $2 AND assigned_to = $3
		       AND (status = $1::text
		            OR (status = 'Pending' AND $1::text = 'Open')
		            OR (status = 'Open' AND $1::text = 'Resolved'))
		     RETURNING *
		 )
		 SELECT `+complaintColumns+` FROM upd c `+complaintJoins,
		status, id, staffID,
	))
	if errors.Is(err, sql.ErrNoRows) {
		// nothing was updated: not found, not yours, or a step the workflow does not allow
		var assignedTo sql.NullInt64
		var current string
		qerr := h.DB.QueryRow(`SELECT assigned_to, status FROM public.complaints WHERE id = $1`, id).Scan(&assignedTo, &current)
		switch {
		case errors.Is(qerr, sql.ErrNoRows):
			c.JSON(http.StatusNotFound, gin.H{"error": "Complaint not found."})
		case qerr != nil:
			log.Println("complaints: staff status lookup failed:", qerr)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not update the status. Please try again."})
		case !assignedTo.Valid || assignedTo.Int64 != staffID:
			c.JSON(http.StatusForbidden, gin.H{"error": "This complaint is not assigned to you."})
		default:
			c.JSON(http.StatusBadRequest, gin.H{"error": "A complaint moves from Pending to Open, then to Resolved."})
		}
		return
	}
	if err != nil {
		log.Println("complaints: staff status update failed:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not update the status. Please try again."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Status updated.", "complaint": complaint})
}

// registerComplaintRoutes: students submit and read their own; the Provost and Maintenance Admin
// read everything and assign / reassign to Staff (they can NOT change a status: there is no admin
// status endpoint); Staff read and set the status of the complaints assigned to them. secured already includes AuthRequired(db).
func registerComplaintRoutes(secured *gin.RouterGroup, h *ComplaintHandler) {
	student := secured.Group("/complaints", RequireRoles(RoleStudent))
	student.POST("", h.Create)
	student.GET("/my", h.ListMine)

	admin := secured.Group("/admin/complaints", RequireRoles(MaintenanceRoles...))
	admin.GET("", h.ListAll)
	admin.PUT("/:id/assign", h.Assign)
	secured.GET("/admin/complaint-assignees", RequireRoles(MaintenanceRoles...), h.Assignees)

	staff := secured.Group("/staff/complaints", RequireRoles(RoleStaff))
	staff.GET("/my", h.ListAssigned)
	staff.PUT("/:id/status", h.StaffStatus)
}
