package main

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type PaymentHandler struct{ DB *sql.DB }

type paymentSettingRequest struct {
	AcademicYear string `json:"academic_year"`
	AnnualFee    int64  `json:"annual_fee"`
	Deadline     string `json:"deadline"`
	Description  string `json:"description"`
}

type paymentIndividualFeeRequest struct {
	AcademicYear string `json:"academic_year"`
	AnnualFee    int64  `json:"annual_fee"`
	Note         string `json:"note"`
}

type paymentRecordRequest struct {
	RegistrationNumber string `json:"registration_number"`
	AcademicYear       string `json:"academic_year"`
	Amount             int64  `json:"amount"`
	PaidAt             string `json:"paid_at"`
	ReceiptNumber      string `json:"receipt_number"`
	Method             string `json:"method"`
	TransactionID      string `json:"transaction_id"`
	Remarks            string `json:"remarks"`
}

type paymentSummary struct {
	AcademicYear string `json:"academic_year"`
	AnnualFee    int64  `json:"annual_fee"`
	TotalPaid    int64  `json:"total_paid"`
	Due          int64  `json:"due"`
	Status       string `json:"status"`
	Deadline     string `json:"deadline"`
	Description  string `json:"description"`
	Configured   bool   `json:"configured"`
}

var academicYearRE = regexp.MustCompile(`^([0-9]{4})-([0-9]{4})$`)

func validAcademicYear(year string) bool {
	m := academicYearRE.FindStringSubmatch(strings.TrimSpace(year))
	if len(m) != 3 {
		return false
	}
	start, _ := strconv.Atoi(m[1])
	end, _ := strconv.Atoi(m[2])
	return end == start+1
}

func defaultAcademicYear() string {
	y := time.Now().Year()
	return strconv.Itoa(y) + "-" + strconv.Itoa(y+1)
}

func (h *PaymentHandler) resolveYear(c *gin.Context) (string, bool) {
	year := strings.TrimSpace(c.Query("academic_year"))
	if year == "" {
		err := h.DB.QueryRow(`SELECT academic_year FROM public.payment_fee_settings WHERE is_active=TRUE ORDER BY updated_at DESC LIMIT 1`).Scan(&year)
		if errors.Is(err, sql.ErrNoRows) {
			year = defaultAcademicYear()
		} else if err != nil {
			log.Println("payments resolve academic year:", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load the active academic year."})
			return "", false
		}
	}
	if !validAcademicYear(year) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Academic year must use the format YYYY-YYYY, for example 2026-2027."})
		return "", false
	}
	return year, true
}

func (h *PaymentHandler) feeForStudent(studentID int64, year string) (int64, string, string, bool, error) {
	var fee int64
	var deadline, description sql.NullString
	var configured bool
	err := h.DB.QueryRow(`
		SELECT annual_fee, COALESCE(deadline::text,''), COALESCE(description,''), TRUE
		FROM public.payment_fee_settings WHERE academic_year=$1`, year).
		Scan(&fee, &deadline, &description, &configured)
	if errors.Is(err, sql.ErrNoRows) {
		fee, deadline.String, description.String, configured = 0, "", "", false
	} else if err != nil {
		return 0, "", "", false, err
	}

	var individual int64
	err = h.DB.QueryRow(`SELECT annual_fee FROM public.payment_student_fees WHERE student_id=$1 AND academic_year=$2`, studentID, year).Scan(&individual)
	if err == nil {
		fee = individual
		configured = true
	} else if !errors.Is(err, sql.ErrNoRows) {
		return 0, "", "", false, err
	}
	return fee, deadline.String, description.String, configured, nil
}

func paymentStatus(fee, paid int64) string {
	if paid <= 0 {
		return "Unpaid"
	}
	if paid >= fee {
		return "Paid"
	}
	return "Partial"
}

func (h *PaymentHandler) summary(studentID int64, year string) (paymentSummary, error) {
	fee, deadline, description, configured, err := h.feeForStudent(studentID, year)
	if err != nil {
		return paymentSummary{}, err
	}
	var paid int64
	if err := h.DB.QueryRow(`SELECT COALESCE(SUM(amount),0) FROM public.payment_transactions WHERE student_id=$1 AND academic_year=$2`, studentID, year).Scan(&paid); err != nil {
		return paymentSummary{}, err
	}
	due := fee - paid
	if due < 0 {
		due = 0
	}
	return paymentSummary{
		AcademicYear: year, AnnualFee: fee, TotalPaid: paid, Due: due,
		Status: paymentStatus(fee, paid), Deadline: deadline,
		Description: description, Configured: configured,
	}, nil
}

func (h *PaymentHandler) MySummary(c *gin.Context) {
	year, ok := h.resolveYear(c)
	if !ok {
		return
	}
	result, err := h.summary(c.GetInt64("user_id"), year)
	if err != nil {
		log.Println("payments student summary:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load your payment information."})
		return
	}
	records, err := h.DB.Query(`
		SELECT p.id,p.amount,p.paid_at::text,p.receipt_number,p.method,
		       COALESCE(p.transaction_id,''),COALESCE(p.remarks,''),COALESCE(u.name,'')
		FROM public.payment_transactions p
		LEFT JOIN public.users u ON u.id=p.recorded_by
		WHERE p.student_id=$1 AND p.academic_year=$2
		ORDER BY p.paid_at DESC,p.id DESC`, c.GetInt64("user_id"), year)
	if err != nil {
		log.Println("payments student history:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load payment history."})
		return
	}
	defer records.Close()
	items := make([]gin.H, 0)
	for records.Next() {
		var id, amount int64
		var paidAt, receipt, method, transactionID, remarks, recordedBy string
		if err := records.Scan(&id, &amount, &paidAt, &receipt, &method, &transactionID, &remarks, &recordedBy); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not read payment history."})
			return
		}
		items = append(items, gin.H{"id": id, "amount": amount, "paid_at": paidAt, "receipt_number": receipt, "method": method, "transaction_id": transactionID, "remarks": remarks, "recorded_by": recordedBy})
	}
	if err := records.Err(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not read payment history."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"payment": result, "records": items})
}

func (h *PaymentHandler) Settings(c *gin.Context) {
	year, ok := h.resolveYear(c)
	if !ok {
		return
	}
	var fee int64
	var deadline, description string
	err := h.DB.QueryRow(`SELECT annual_fee,COALESCE(deadline::text,''),COALESCE(description,'') FROM public.payment_fee_settings WHERE academic_year=$1`, year).Scan(&fee, &deadline, &description)
	if errors.Is(err, sql.ErrNoRows) {
		c.JSON(http.StatusOK, gin.H{"academic_year": year, "annual_fee": 0, "deadline": "", "description": "", "configured": false})
		return
	}
	if err != nil {
		log.Println("payments settings:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load fee settings."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"academic_year": year, "annual_fee": fee, "deadline": deadline, "description": description, "configured": true})
}

func (h *PaymentHandler) SaveSettings(c *gin.Context) {
	var req paymentSettingRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid fee settings."})
		return
	}
	req.AcademicYear = strings.TrimSpace(req.AcademicYear)
	req.Deadline = strings.TrimSpace(req.Deadline)
	req.Description = strings.TrimSpace(req.Description)
	if !validAcademicYear(req.AcademicYear) || req.AnnualFee <= 0 || req.AnnualFee > 100000000 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Enter a valid academic year and annual fee greater than zero."})
		return
	}
	var deadline interface{}
	if req.Deadline != "" {
		if _, err := time.Parse("2006-01-02", req.Deadline); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Deadline must be a valid date."})
			return
		}
		deadline = req.Deadline
	}
	if len([]rune(req.Description)) > 500 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Description must be 500 characters or fewer."})
		return
	}
	tx, err := h.DB.Begin()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not save fee settings."})
		return
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`UPDATE public.payment_fee_settings SET is_active=FALSE WHERE is_active=TRUE`); err != nil {
		log.Println("payments deactivate settings:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not update active academic year."})
		return
	}
	_, err = tx.Exec(`
		INSERT INTO public.payment_fee_settings(academic_year,annual_fee,deadline,description,is_active,created_by,updated_by)
		VALUES($1,$2,$3,$4,TRUE,$5,$5)
		ON CONFLICT(academic_year) DO UPDATE SET annual_fee=EXCLUDED.annual_fee,
		deadline=EXCLUDED.deadline,description=EXCLUDED.description,is_active=TRUE,
		updated_by=EXCLUDED.updated_by,updated_at=NOW()`,
		req.AcademicYear, req.AnnualFee, deadline, req.Description, c.GetInt64("user_id"))
	if err != nil {
		log.Println("payments save settings:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not save annual fee settings."})
		return
	}
	if err = tx.Commit(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not finish saving fee settings."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Annual fee settings saved.", "academic_year": req.AcademicYear})
}

func (h *PaymentHandler) Students(c *gin.Context) {
	year, ok := h.resolveYear(c)
	if !ok {
		return
	}
	q := strings.TrimSpace(c.Query("q"))
	rows, err := h.DB.Query(`
		SELECT u.id,u.name,u.registration_number,COALESCE(u.department,''),COALESCE(u.room_number,''),
		       COALESCE(sf.annual_fee,fs.annual_fee,0),COALESCE(p.total_paid,0),
		       COALESCE(fs.deadline::text,''), (fs.id IS NOT NULL OR sf.id IS NOT NULL), (sf.id IS NOT NULL), COALESCE(sf.note,'')
		FROM public.users u
		LEFT JOIN public.payment_fee_settings fs ON fs.academic_year=$1
		LEFT JOIN public.payment_student_fees sf ON sf.student_id=u.id AND sf.academic_year=$1
		LEFT JOIN (SELECT student_id,SUM(amount) AS total_paid FROM public.payment_transactions WHERE academic_year=$1 GROUP BY student_id) p ON p.student_id=u.id
		WHERE u.role=$2 AND ($3='' OR u.name ILIKE '%'||$3||'%' OR u.registration_number ILIKE '%'||$3||'%' OR u.room_number ILIKE '%'||$3||'%')
		ORDER BY lower(u.name)`, year, RoleStudent, q)
	if err != nil {
		log.Println("payments students:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load student payment list."})
		return
	}
	defer rows.Close()
	items := make([]gin.H, 0)
	var totalFee, totalPaid, totalDue int64
	var dueCount int
	for rows.Next() {
		var id, fee, paid int64
		var name, reg, dept, room, deadline, individualNote string
		var configured, individualFee bool
		if err := rows.Scan(&id, &name, &reg, &dept, &room, &fee, &paid, &deadline, &configured, &individualFee, &individualNote); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not read student payment list."})
			return
		}
		due := fee - paid
		if due < 0 {
			due = 0
		}
		status := "Not set"
		if configured {
			status = paymentStatus(fee, paid)
		}
		items = append(items, gin.H{"student_id": id, "name": name, "registration_number": reg, "department": dept, "room_number": room, "annual_fee": fee, "total_paid": paid, "due": due, "status": status, "deadline": deadline, "configured": configured, "individual_fee": individualFee, "individual_note": individualNote})
		totalFee += fee
		totalPaid += paid
		totalDue += due
		if due > 0 {
			dueCount++
		}
	}
	if err := rows.Err(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not read student payment list."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"academic_year": year, "students": items, "total_students": len(items), "total_fee": totalFee, "total_paid": totalPaid, "total_due": totalDue, "students_with_due": dueCount})
}

func (h *PaymentHandler) StudentDetail(c *gin.Context) {
	year, ok := h.resolveYear(c)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid student ID."})
		return
	}
	var name, reg, dept, room string
	err = h.DB.QueryRow(`SELECT name,registration_number,COALESCE(department,''),COALESCE(room_number,'') FROM public.users WHERE id=$1 AND role=$2`, id, RoleStudent).Scan(&name, &reg, &dept, &room)
	if errors.Is(err, sql.ErrNoRows) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Student not found."})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load student."})
		return
	}
	summary, err := h.summary(id, year)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load student payment summary."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"student": gin.H{"id": id, "name": name, "registration_number": reg, "department": dept, "room_number": room}, "payment": summary})
}

func (h *PaymentHandler) SaveIndividualFee(c *gin.Context) {
	year, ok := h.resolveYear(c)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid student ID."})
		return
	}
	var req paymentIndividualFeeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid individual fee."})
		return
	}
	if req.AcademicYear != "" {
		year = strings.TrimSpace(req.AcademicYear)
	}
	if !validAcademicYear(year) || req.AnnualFee < 0 || req.AnnualFee > 100000000 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Enter a valid academic year and individual fee."})
		return
	}
	if len([]rune(req.Note)) > 500 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Note must be 500 characters or fewer."})
		return
	}
	var exists bool
	if err := h.DB.QueryRow(`SELECT EXISTS(SELECT 1 FROM public.users WHERE id=$1 AND role=$2)`, id, RoleStudent).Scan(&exists); err != nil || !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Student not found."})
		return
	}
	_, err = h.DB.Exec(`INSERT INTO public.payment_student_fees(student_id,academic_year,annual_fee,note,created_by,updated_by)
		VALUES($1,$2,$3,$4,$5,$5) ON CONFLICT(student_id,academic_year) DO UPDATE SET annual_fee=EXCLUDED.annual_fee,note=EXCLUDED.note,updated_by=EXCLUDED.updated_by,updated_at=NOW()`,
		id, year, req.AnnualFee, strings.TrimSpace(req.Note), c.GetInt64("user_id"))
	if err != nil {
		log.Println("payments individual fee:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not save individual student fee."})
		return
	}
	_, notifyErr := h.DB.Exec(`INSERT INTO public.notifications(recipient_user_id,actor_user_id,message,is_read,type)
		VALUES($1,$2,$3,FALSE,'payment')`, id, c.GetInt64("user_id"),
		"Your annual hall fee for academic year "+year+" has been updated to ৳"+strconv.FormatInt(req.AnnualFee, 10)+".")
	if notifyErr != nil {
		log.Println("payments individual fee notification:", notifyErr)
	}
	summary, summaryErr := h.summary(id, year)
	if summaryErr != nil {
		log.Println("payments individual fee summary:", summaryErr)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Fee saved, but the updated student summary could not be loaded."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Individual fee saved.", "academic_year": year, "payment": summary})
}

func (h *PaymentHandler) DeleteIndividualFee(c *gin.Context) {
	year, ok := h.resolveYear(c)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid student ID."})
		return
	}
	_, err = h.DB.Exec(`DELETE FROM public.payment_student_fees WHERE student_id=$1 AND academic_year=$2`, id, year)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not remove individual fee override."})
		return
	}
	_, notifyErr := h.DB.Exec(`INSERT INTO public.notifications(recipient_user_id,actor_user_id,message,is_read,type)
		VALUES($1,$2,$3,FALSE,'payment')`, id, c.GetInt64("user_id"),
		"Your individual hall fee override for academic year "+year+" was removed. The standard fee now applies.")
	if notifyErr != nil {
		log.Println("payments remove individual fee notification:", notifyErr)
	}
	summary, summaryErr := h.summary(id, year)
	if summaryErr != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Fee override removed, but the updated student summary could not be loaded."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Individual fee override removed.", "academic_year": year, "payment": summary})
}

func (h *PaymentHandler) SaveRecord(c *gin.Context) {
	var req paymentRecordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid payment information."})
		return
	}
	req.RegistrationNumber = strings.TrimSpace(req.RegistrationNumber)
	req.AcademicYear = strings.TrimSpace(req.AcademicYear)
	req.ReceiptNumber = strings.TrimSpace(req.ReceiptNumber)
	req.Method = strings.TrimSpace(req.Method)
	req.TransactionID = strings.TrimSpace(req.TransactionID)
	req.Remarks = strings.TrimSpace(req.Remarks)
	if !validAcademicYear(req.AcademicYear) || req.RegistrationNumber == "" || req.Amount <= 0 || req.Amount > 100000000 || req.ReceiptNumber == "" || len(req.ReceiptNumber) > 100 || req.TransactionID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Enter a valid student, academic year, amount, receipt number and transaction ID."})
		return
	}
	paidAt, err := time.Parse("2006-01-02", req.PaidAt)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Payment date must be valid."})
		return
	}
	allowed := map[string]bool{"Cash": true, "bKash": true, "Nagad": true, "Bank Transfer": true, "Other": true}
	if !allowed[req.Method] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Choose a valid payment method."})
		return
	}
	if len(req.TransactionID) > 100 || len([]rune(req.Remarks)) > 500 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Transaction ID or remarks are too long."})
		return
	}

	tx, err := h.DB.Begin()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not save payment."})
		return
	}
	defer tx.Rollback()
	var studentID int64
	var studentName string
	err = tx.QueryRow(`SELECT id,name FROM public.users WHERE registration_number=$1 AND role=$2 FOR UPDATE`, req.RegistrationNumber, RoleStudent).Scan(&studentID, &studentName)
	if errors.Is(err, sql.ErrNoRows) {
		c.JSON(http.StatusNotFound, gin.H{"error": "No student found with this registration number."})
		return
	}
	if err != nil {
		log.Println("payments find student:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not find student."})
		return
	}
	var fee int64
	err = tx.QueryRow(`SELECT COALESCE((SELECT annual_fee FROM public.payment_student_fees WHERE student_id=$1 AND academic_year=$2),(SELECT annual_fee FROM public.payment_fee_settings WHERE academic_year=$2),0)`, studentID, req.AcademicYear).Scan(&fee)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not calculate the student's fee."})
		return
	}
	var paid int64
	if err = tx.QueryRow(`SELECT COALESCE(SUM(amount),0) FROM public.payment_transactions WHERE student_id=$1 AND academic_year=$2`, studentID, req.AcademicYear).Scan(&paid); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not calculate previous payments."})
		return
	}
	due := fee - paid
	if due <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "This student has no outstanding due for this academic year."})
		return
	}
	if req.Amount > due {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Payment exceeds the remaining due of ৳" + strconv.FormatInt(due, 10) + "."})
		return
	}
	var recordID int64
	err = tx.QueryRow(`INSERT INTO public.payment_transactions(student_id,academic_year,amount,paid_at,receipt_number,method,transaction_id,remarks,recorded_by)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`,
		studentID, req.AcademicYear, req.Amount, paidAt, req.ReceiptNumber, req.Method, req.TransactionID, req.Remarks, c.GetInt64("user_id")).Scan(&recordID)
	if err != nil {
		log.Println("payments insert record:", err)
		c.JSON(http.StatusConflict, gin.H{"error": "Could not save payment. Check that the receipt number has not already been used."})
		return
	}
	_, err = tx.Exec(`INSERT INTO public.notifications(recipient_user_id,actor_user_id,message,is_read,type) VALUES($1,$2,$3,FALSE,'payment')`,
		studentID, c.GetInt64("user_id"), "Payment of ৳"+strconv.FormatInt(req.Amount, 10)+" recorded for academic year "+req.AcademicYear+". Receipt: "+req.ReceiptNumber)
	if err != nil {
		log.Println("payments notification:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Payment could not be completed because the student notification failed."})
		return
	}
	if err = tx.Commit(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not finish saving payment."})
		return
	}
	newPaid := paid + req.Amount
	newDue := fee - newPaid
	if newDue < 0 {
		newDue = 0
	}
	c.JSON(http.StatusCreated, gin.H{"message": "Payment recorded successfully.", "record_id": recordID, "student_name": studentName, "academic_year": req.AcademicYear, "annual_fee": fee, "total_paid": newPaid, "due": newDue, "status": paymentStatus(fee, newPaid)})
}

func (h *PaymentHandler) Records(c *gin.Context) {
	year, ok := h.resolveYear(c)
	if !ok {
		return
	}
	q := strings.TrimSpace(c.Query("q"))
	rows, err := h.DB.Query(`SELECT p.id,p.academic_year,p.amount,p.paid_at::text,p.receipt_number,p.method,
		COALESCE(p.transaction_id,''),u.name,u.registration_number,COALESCE(a.name,'')
		FROM public.payment_transactions p JOIN public.users u ON u.id=p.student_id
		LEFT JOIN public.users a ON a.id=p.recorded_by
		WHERE p.academic_year=$1 AND ($2='' OR u.name ILIKE '%'||$2||'%' OR u.registration_number ILIKE '%'||$2||'%' OR p.receipt_number ILIKE '%'||$2||'%')
		ORDER BY p.paid_at DESC,p.id DESC LIMIT 500`, year, q)
	if err != nil {
		log.Println("payments records:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load payment records."})
		return
	}
	defer rows.Close()
	items := make([]gin.H, 0)
	for rows.Next() {
		var id, amount int64
		var academicYear, paidAt, receipt, method, transactionID, name, reg, recordedBy string
		if err := rows.Scan(&id, &academicYear, &amount, &paidAt, &receipt, &method, &transactionID, &name, &reg, &recordedBy); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not read payment records."})
			return
		}
		items = append(items, gin.H{"id": id, "academic_year": academicYear, "amount": amount, "paid_at": paidAt, "receipt_number": receipt, "method": method, "transaction_id": transactionID, "student_name": name, "registration_number": reg, "recorded_by": recordedBy})
	}
	c.JSON(http.StatusOK, gin.H{"records": items, "total": len(items)})
}

type legacyPaymentImportItem struct {
	RegistrationNumber string `json:"registration_number"`
	Amount             int64  `json:"amount"`
	PaidAt             string `json:"paid_at"`
	ReceiptNumber      string `json:"receipt_number"`
}

type legacyPaymentImportRequest struct {
	AcademicYear string                    `json:"academic_year"`
	Records      []legacyPaymentImportItem `json:"records"`
}

// ImportLegacy preserves transactions explicitly saved in the old browser localStorage.
// The frontend sends only an existing PAY_KEY value, never the JavaScript demo seed data.
func (h *PaymentHandler) ImportLegacy(c *gin.Context) {
	var req legacyPaymentImportRequest
	if err := c.ShouldBindJSON(&req); err != nil || !validAcademicYear(strings.TrimSpace(req.AcademicYear)) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid legacy payment import request."})
		return
	}
	if len(req.Records) == 0 || len(req.Records) > 5000 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No saved legacy transactions were supplied, or the import is too large."})
		return
	}
	tx, err := h.DB.Begin()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not start legacy payment import."})
		return
	}
	defer tx.Rollback()
	imported, skipped := 0, 0
	for _, item := range req.Records {
		reg := strings.TrimSpace(item.RegistrationNumber)
		receipt := strings.TrimSpace(item.ReceiptNumber)
		paidAt, dateErr := time.Parse("2006-01-02", strings.TrimSpace(item.PaidAt))
		if reg == "" || receipt == "" || len(receipt) > 100 || item.Amount <= 0 || dateErr != nil {
			skipped++
			continue
		}
		var studentID int64
		if err := tx.QueryRow(`SELECT id FROM public.users WHERE registration_number=$1 AND role=$2`, reg, RoleStudent).Scan(&studentID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				skipped++
				continue
			}
			log.Println("payments legacy import student lookup:", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not look up a student during legacy import."})
			return
		}
		result, err := tx.Exec(`INSERT INTO public.payment_transactions(student_id,academic_year,amount,paid_at,receipt_number,method,remarks,recorded_by)
			VALUES($1,$2,$3,$4,$5,'Other','Imported from legacy browser payment records',$6)
			ON CONFLICT DO NOTHING`, studentID, req.AcademicYear, item.Amount, paidAt, receipt, c.GetInt64("user_id"))
		if err != nil {
			log.Println("payments legacy import:", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not import legacy payment records."})
			return
		}
		n, _ := result.RowsAffected()
		if n > 0 {
			imported++
		} else {
			skipped++
		}
	}
	if err := tx.Commit(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not finish legacy payment import."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Legacy payment import finished.", "imported": imported, "skipped": skipped, "academic_year": req.AcademicYear})
}

func registerPaymentRoutes(secured *gin.RouterGroup, h *PaymentHandler) {
	secured.GET("/payments/me", RequireRoles(RoleStudent), h.MySummary)
	admin := secured.Group("/admin/payments", RequireRoles(PaymentRoles...))
	admin.GET("/settings", h.Settings)
	admin.PUT("/settings", h.SaveSettings)
	admin.GET("/students", h.Students)
	admin.GET("/students/:id", h.StudentDetail)
	admin.PUT("/students/:id/fee", h.SaveIndividualFee)
	admin.DELETE("/students/:id/fee", h.DeleteIndividualFee)
	admin.POST("/records", h.SaveRecord)
	admin.GET("/records", h.Records)
	admin.POST("/legacy-import", h.ImportLegacy)
}
