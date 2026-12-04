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

// Column / content limits of public.notices (see schema.sql).
const (
	maxNoticeTitle = 200
	maxNoticeBody  = 5000
)

// Categories offered by the notice forms. The server is the final judge.
var noticeCategories = []string{"General", "Payment", "Maintenance", "Event", "Dining"}

func isNoticeCategory(c string) bool {
	for _, k := range noticeCategories {
		if k == c {
			return true
		}
	}
	return false
}

type NoticeHandler struct {
	DB *sql.DB
}

// NoticeRequest is the body of POST and PUT. The creator and role are never read from the
// client: the creator comes from the JWT (AuthRequired puts it in the context).
type NoticeRequest struct {
	Title    string `json:"title"`
	Category string `json:"category"`
	Body     string `json:"body"`
}

type Notice struct {
	ID            int64     `json:"id"`
	Title         string    `json:"title"`
	Category      string    `json:"category"`
	Body          string    `json:"body"`
	CreatedBy     *int64    `json:"created_by"`
	CreatedByName string    `json:"created_by_name"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
	Edited        bool      `json:"edited"`
}

// noticeColumns is shared by every query: the creator's name always comes from users via a JOIN.
// A notice whose author account was deleted keeps existing (created_by becomes NULL).
const noticeColumns = `n.id, n.title, n.category, n.content, n.created_by,
	COALESCE(u.name, 'Hall Authority'), n.created_at, n.updated_at`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanNotice(s rowScanner) (Notice, error) {
	var n Notice
	var by sql.NullInt64
	if err := s.Scan(&n.ID, &n.Title, &n.Category, &n.Body, &by, &n.CreatedByName, &n.CreatedAt, &n.UpdatedAt); err != nil {
		return n, err
	}
	if by.Valid {
		v := by.Int64
		n.CreatedBy = &v
	}
	n.Edited = n.UpdatedAt.After(n.CreatedAt)
	return n, nil
}

func cleanNoticeRequest(r *NoticeRequest) {
	r.Title = strings.TrimSpace(r.Title)
	r.Category = strings.TrimSpace(r.Category)
	r.Body = strings.TrimSpace(r.Body)
}

// validateNoticeRequest returns a readable message for the first problem, or "".
// Call cleanNoticeRequest first (whitespace-only values become empty there).
func validateNoticeRequest(r NoticeRequest) string {
	switch {
	case r.Title == "":
		return "Title is required."
	case r.Category == "":
		return "Category is required."
	case r.Body == "":
		return "Details are required."
	case utf8.RuneCountInString(r.Title) > maxNoticeTitle:
		return "Title must be at most 200 characters."
	case utf8.RuneCountInString(r.Body) > maxNoticeBody:
		return "Details must be at most 5000 characters."
	case !isNoticeCategory(r.Category):
		return "Select a valid category: General, Payment, Maintenance, Event or Dining."
	}
	return ""
}

// likePattern turns user text into a "contains" pattern, escaping LIKE wildcards so that
// searching for "50%" does not match everything.
func likePattern(q string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(q) + "%"
}

// parseNoticeID reads :id; ok is false (and a 400 has been sent) for anything but a positive integer.
func parseNoticeID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid notice ID."})
		return 0, false
	}
	return id, true
}

// mayManage is defence in depth on top of the RequireRoles route middleware.
func (h *NoticeHandler) mayManage(c *gin.Context) bool {
	role := c.GetString("role")
	for _, r := range MaintenanceRoles {
		if r == role {
			return true
		}
	}
	c.JSON(http.StatusForbidden, gin.H{"error": "Only the Provost or Maintenance Admin can manage notices."})
	return false
}

// bindNotice reads, cleans and validates the JSON body. It answers 400 itself when invalid.
func bindNotice(c *gin.Context) (NoticeRequest, bool) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	var req NoticeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request."})
		return req, false
	}
	cleanNoticeRequest(&req)
	if message := validateNoticeRequest(req); message != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": message})
		return req, false
	}
	return req, true
}

// List: GET /api/notices?q=text&category=Payment  (any logged-in user), newest first.
func (h *NoticeHandler) List(c *gin.Context) {
	q := strings.TrimSpace(c.Query("q"))
	category := strings.TrimSpace(c.Query("category"))
	if strings.EqualFold(category, "all") {
		category = ""
	}
	if category != "" && !isNoticeCategory(category) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid category."})
		return
	}
	pattern := ""
	if q != "" {
		pattern = likePattern(q)
	}

	rows, err := h.DB.Query(
		`SELECT `+noticeColumns+`
		 FROM public.notices n
		 LEFT JOIN public.users u ON u.id = n.created_by
		 WHERE ($1::text = '' OR n.category = $1::text)
		   AND ($2::text = '' OR n.title ILIKE $2::text OR n.content ILIKE $2::text)
		 ORDER BY n.created_at DESC, n.id DESC`,
		category, pattern,
	)
	if err != nil {
		log.Println("notices: list query failed:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load notices."})
		return
	}
	defer rows.Close()

	notices := make([]Notice, 0)
	for rows.Next() {
		n, err := scanNotice(rows)
		if err != nil {
			log.Println("notices: could not read notice:", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load notices."})
			return
		}
		notices = append(notices, n)
	}
	if err := rows.Err(); err != nil {
		log.Println("notices: list iteration failed:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load notices."})
		return
	}

	c.JSON(http.StatusOK, gin.H{"notices": notices, "total": len(notices)})
}

// Create: POST /api/notices (Provost, Maintenance Admin).
func (h *NoticeHandler) Create(c *gin.Context) {
	if !h.mayManage(c) {
		return
	}
	req, ok := bindNotice(c)
	if !ok {
		return
	}
	userID := c.GetInt64("user_id") // from the verified JWT, never from the request body
	if userID <= 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Please log in."})
		return
	}

	// Publish the notice and create one notification for every current student in a
	// single transaction. This prevents a notice from being published without its alerts.
	tx, err := h.DB.BeginTx(c.Request.Context(), nil)
	if err != nil {
		log.Println("notices: begin publish transaction failed:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not publish the notice. Please try again."})
		return
	}
	defer tx.Rollback()

	n, err := scanNotice(tx.QueryRowContext(c.Request.Context(),
		`WITH ins AS (
		     INSERT INTO public.notices (title, category, content, created_by)
		     VALUES ($1, $2, $3, $4)
		     RETURNING *
		 )
		 SELECT `+noticeColumns+`
		 FROM ins n
		 LEFT JOIN public.users u ON u.id = n.created_by`,
		req.Title, req.Category, req.Body, userID,
	))
	if err != nil {
		log.Println("notices: create failed:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not publish the notice. Please try again."})
		return
	}

	result, err := tx.ExecContext(c.Request.Context(),
		`INSERT INTO public.notifications (recipient_user_id, actor_user_id, notice_id, message, is_read)
		 SELECT id, $1, $2, $3, FALSE
		 FROM public.users
		 WHERE role = 'student'`,
		userID, n.ID, "published a new notice: "+n.Title,
	)
	if err != nil {
		log.Println("notices: student notification insert failed:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "The notice could not be published because student notifications could not be created."})
		return
	}
	notified, err := result.RowsAffected()
	if err != nil {
		log.Println("notices: notification count failed:", err)
		notified = 0
	}

	if err := tx.Commit(); err != nil {
		log.Println("notices: commit publish transaction failed:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not publish the notice. Please try again."})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message":           "Notice published and students notified.",
		"notice":            n,
		"students_notified": notified,
	})
}

// Update: PUT /api/notices/:id (Provost, Maintenance Admin). The original author is kept.
func (h *NoticeHandler) Update(c *gin.Context) {
	if !h.mayManage(c) {
		return
	}
	id, ok := parseNoticeID(c)
	if !ok {
		return
	}
	req, ok := bindNotice(c)
	if !ok {
		return
	}

	n, err := scanNotice(h.DB.QueryRow(
		`WITH upd AS (
		     UPDATE public.notices
		     SET title = $1, category = $2, content = $3, updated_at = clock_timestamp()
		     WHERE id = $4
		     RETURNING *
		 )
		 SELECT `+noticeColumns+`
		 FROM upd n
		 LEFT JOIN public.users u ON u.id = n.created_by`,
		req.Title, req.Category, req.Body, id,
	))
	if errors.Is(err, sql.ErrNoRows) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Notice not found."})
		return
	}
	if err != nil {
		log.Println("notices: update failed:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not update the notice. Please try again."})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Notice updated.", "notice": n})
}

// Delete: DELETE /api/notices/:id (Provost, Maintenance Admin).
func (h *NoticeHandler) Delete(c *gin.Context) {
	if !h.mayManage(c) {
		return
	}
	id, ok := parseNoticeID(c)
	if !ok {
		return
	}

	res, err := h.DB.Exec(`DELETE FROM public.notices WHERE id = $1`, id)
	if err != nil {
		log.Println("notices: delete failed:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not delete the notice. Please try again."})
		return
	}
	if affected, err := res.RowsAffected(); err == nil && affected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "Notice not found."})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Notice deleted."})
}

// registerNoticeRoutes: everyone logged in may read; only MaintenanceRoles (Provost and
// Maintenance Admin) may write. secured already includes AuthRequired(db).
func registerNoticeRoutes(secured *gin.RouterGroup, h *NoticeHandler) {
	secured.GET("/notices", h.List)

	manage := secured.Group("/notices", RequireRoles(MaintenanceRoles...))
	manage.POST("", h.Create)
	manage.PUT("/:id", h.Update)
	manage.DELETE("/:id", h.Delete)
}
