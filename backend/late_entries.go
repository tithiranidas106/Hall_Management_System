package main

import (
	"database/sql"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type LateEntryHandler struct{ DB *sql.DB }

type lateEntryRecord struct {
	ID                 int64  `json:"id"`
	StudentID          int64  `json:"student_id"`
	StudentName        string `json:"student_name"`
	RegistrationNumber string `json:"registration_number"`
	Department         string `json:"department"`
	RoomNumber         string `json:"room_number"`
	Reason             string `json:"reason"`
	RecordedBy         string `json:"recorded_by"`
	EntryDate          string `json:"date"`
	EntryTime          string `json:"time"`
	EntryAt            string `json:"entry_at"`
}

type lateEntryCreateRequest struct {
	RegistrationNumber string `json:"registration_number"`
	Reason             string `json:"reason"`
}

var lateEntryDateRE = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func (h *LateEntryHandler) SearchStudents(c *gin.Context) {
	q := strings.TrimSpace(c.Query("q"))
	rows, err := h.DB.Query(`
		SELECT id, name, registration_number, COALESCE(department,''), COALESCE(room_number,'')
		FROM public.users
		WHERE role=$1 AND (
			$2 = '' OR name ILIKE '%' || $2 || '%' OR registration_number ILIKE '%' || $2 || '%'
			OR room_number ILIKE '%' || $2 || '%'
		)
		ORDER BY lower(name) LIMIT 30`, RoleStudent, q)
	if err != nil {
		log.Println("late entry student search:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not search students."})
		return
	}
	defer rows.Close()
	students := make([]gin.H, 0)
	for rows.Next() {
		var id int64
		var name, reg, dept, room string
		if err := rows.Scan(&id, &name, &reg, &dept, &room); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not read students."})
			return
		}
		students = append(students, gin.H{
			"id": id, "name": name, "registration_number": reg,
			"department": dept, "room_number": room,
		})
	}
	if err := rows.Err(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not read students."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"students": students, "total": len(students)})
}

func (h *LateEntryHandler) Create(c *gin.Context) {
	var req lateEntryCreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Enter a valid student registration number."})
		return
	}
	req.RegistrationNumber = strings.TrimSpace(req.RegistrationNumber)
	req.Reason = strings.TrimSpace(req.Reason)
	if req.RegistrationNumber == "" || len(req.RegistrationNumber) > 50 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Enter a valid student registration number."})
		return
	}
	if len([]rune(req.Reason)) > 500 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Reason must be 500 characters or fewer."})
		return
	}
	if req.Reason == "" {
		req.Reason = "Not specified"
	}

	var record lateEntryRecord
	err := h.DB.QueryRow(`
		INSERT INTO public.late_entry_records (student_id, recorded_by, reason)
		SELECT s.id, $1, $3
		FROM public.users s
		WHERE s.role=$2 AND lower(s.registration_number)=lower($4)
		RETURNING id, student_id, reason`,
		c.GetInt64("user_id"), RoleStudent, req.Reason, req.RegistrationNumber,
	).Scan(&record.ID, &record.StudentID, &record.Reason)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "No student found with that registration number."})
		return
	}
	if err != nil {
		log.Println("late entry create:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not save the late entry."})
		return
	}

	// Return authoritative student and guard details from the database.
	err = h.DB.QueryRow(`
		SELECT s.name, s.registration_number, COALESCE(s.department,''), COALESCE(s.room_number,''),
		       g.name, to_char(l.entry_at AT TIME ZONE 'Asia/Dhaka','YYYY-MM-DD'),
		       to_char(l.entry_at AT TIME ZONE 'Asia/Dhaka','HH24:MI'),
		       to_char(l.entry_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS"Z"')
		FROM public.late_entry_records l
		JOIN public.users s ON s.id=l.student_id
		JOIN public.users g ON g.id=l.recorded_by
		WHERE l.id=$1`, record.ID).Scan(
		&record.StudentName, &record.RegistrationNumber, &record.Department, &record.RoomNumber,
		&record.RecordedBy, &record.EntryDate, &record.EntryTime, &record.EntryAt,
	)
	if err != nil {
		log.Println("late entry read after create:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Entry was saved but could not be loaded."})
		return
	}

	// Late-entry records are saved without generating a notification.

	// Notify only the affected student. Never send this alert to the security guard.
	_, notifyErr := h.DB.Exec(`
		INSERT INTO public.notifications(recipient_user_id, actor_user_id, message, is_read)
		SELECT s.id, $2, $3, FALSE
		FROM public.users s
		WHERE s.id=$1 AND s.role=$4`,
		record.StudentID, c.GetInt64("user_id"),
		"Security recorded a late entry for "+record.EntryDate+" at "+record.EntryTime+".",
		RoleStudent)
	if notifyErr != nil {
		log.Println("late entry student notification:", notifyErr)
	}

	c.JSON(http.StatusCreated, gin.H{"message": "Late entry recorded successfully.", "record": record})
}

func (h *LateEntryHandler) list(c *gin.Context) {
	date := strings.TrimSpace(c.Query("date"))
	if date != "" {
		if !lateEntryDateRE.MatchString(date) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Date must be YYYY-MM-DD."})
			return
		}
		if _, err := time.Parse("2006-01-02", date); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid date."})
			return
		}
	}
	q := strings.TrimSpace(c.Query("q"))
	query := `
		SELECT l.id, l.student_id, s.name, s.registration_number,
		       COALESCE(s.department,''), COALESCE(s.room_number,''), l.reason, g.name,
		       to_char(l.entry_at AT TIME ZONE 'Asia/Dhaka','YYYY-MM-DD'),
		       to_char(l.entry_at AT TIME ZONE 'Asia/Dhaka','HH24:MI'),
		       to_char(l.entry_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS"Z"')
		FROM public.late_entry_records l
		JOIN public.users s ON s.id=l.student_id
		JOIN public.users g ON g.id=l.recorded_by
		WHERE ($1::date IS NULL OR (l.entry_at AT TIME ZONE 'Asia/Dhaka')::date=$1::date)
		  AND ($2='' OR s.name ILIKE '%'||$2||'%' OR s.registration_number ILIKE '%'||$2||'%'
		       OR s.room_number ILIKE '%'||$2||'%')
		ORDER BY l.entry_at DESC, l.id DESC LIMIT 500`
	rows, err := h.DB.Query(query, nullDate(date), q)
	if err != nil {
		log.Println("late entry list:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load late entry records."})
		return
	}
	defer rows.Close()
	records := make([]lateEntryRecord, 0)
	for rows.Next() {
		var r lateEntryRecord
		if err := rows.Scan(&r.ID, &r.StudentID, &r.StudentName, &r.RegistrationNumber,
			&r.Department, &r.RoomNumber, &r.Reason, &r.RecordedBy,
			&r.EntryDate, &r.EntryTime, &r.EntryAt); err != nil {
			log.Println("late entry scan:", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not read late entry records."})
			return
		}
		records = append(records, r)
	}
	if err := rows.Err(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not read late entry records."})
		return
	}

	var total, today, month int
	countQuery := `SELECT COUNT(*),
		COUNT(*) FILTER (WHERE (entry_at AT TIME ZONE 'Asia/Dhaka')::date=(now() AT TIME ZONE 'Asia/Dhaka')::date),
		COUNT(*) FILTER (WHERE date_trunc('month', entry_at AT TIME ZONE 'Asia/Dhaka')=date_trunc('month', now() AT TIME ZONE 'Asia/Dhaka'))
		FROM public.late_entry_records`
	if err := h.DB.QueryRow(countQuery).Scan(&total, &today, &month); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not count late entry records."})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"records": records, "total_count": total, "today_count": today,
		"month_count": month, "shown_count": len(records),
	})
}

func nullDate(date string) interface{} {
	if date == "" {
		return nil
	}
	return date
}

func (h *LateEntryHandler) SecurityList(c *gin.Context) { h.list(c) }
func (h *LateEntryHandler) AdminList(c *gin.Context)    { h.list(c) }

func (h *LateEntryHandler) MyRecords(c *gin.Context) {
	rows, err := h.DB.Query(`
		SELECT l.id, l.student_id, s.name, s.registration_number,
		       COALESCE(s.department,''), COALESCE(s.room_number,''), l.reason, g.name,
		       to_char(l.entry_at AT TIME ZONE 'Asia/Dhaka','YYYY-MM-DD'),
		       to_char(l.entry_at AT TIME ZONE 'Asia/Dhaka','HH24:MI'),
		       to_char(l.entry_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS"Z"')
		FROM public.late_entry_records l
		JOIN public.users s ON s.id=l.student_id
		JOIN public.users g ON g.id=l.recorded_by
		WHERE l.student_id=$1
		ORDER BY l.entry_at DESC, l.id DESC LIMIT 200`, c.GetInt64("user_id"))
	if err != nil {
		log.Println("my late entries:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load your late entry history."})
		return
	}
	defer rows.Close()
	records := make([]lateEntryRecord, 0)
	for rows.Next() {
		var r lateEntryRecord
		if err := rows.Scan(&r.ID, &r.StudentID, &r.StudentName, &r.RegistrationNumber,
			&r.Department, &r.RoomNumber, &r.Reason, &r.RecordedBy,
			&r.EntryDate, &r.EntryTime, &r.EntryAt); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not read your late entry history."})
			return
		}
		records = append(records, r)
	}
	if err := rows.Err(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not read your late entry history."})
		return
	}
	var monthCount, todayCount, totalCount int
	err = h.DB.QueryRow(`
		SELECT COUNT(*),
		       COUNT(*) FILTER (WHERE date_trunc('month', entry_at AT TIME ZONE 'Asia/Dhaka')=date_trunc('month', now() AT TIME ZONE 'Asia/Dhaka')),
		       COUNT(*) FILTER (WHERE (entry_at AT TIME ZONE 'Asia/Dhaka')::date=(now() AT TIME ZONE 'Asia/Dhaka')::date)
		FROM public.late_entry_records WHERE student_id=$1`, c.GetInt64("user_id")).Scan(&totalCount, &monthCount, &todayCount)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not count your late entries."})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"records": records, "total_count": totalCount,
		"month_count": monthCount, "today_count": todayCount,
	})
}

func registerLateEntryRoutes(secured *gin.RouterGroup, h *LateEntryHandler) {
	secured.GET("/late-entries/my", RequireRoles(RoleStudent), h.MyRecords)
	security := secured.Group("/security", RequireRoles(RoleSecurity))
	security.GET("/students", h.SearchStudents)
	security.POST("/late-entries", h.Create)
	security.GET("/late-entries", h.SecurityList)
	secured.GET("/admin/late-entries", RequireRoles(RoleProvost), h.AdminList)
}
