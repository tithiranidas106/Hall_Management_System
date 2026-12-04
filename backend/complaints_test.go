package main

// Unit tests for the complaint box that need NO database: validation, role checks and
// database-failure handling (unreachableDB, callJSON and the stub-auth idea come from notices_test.go).
// Tests that need real PostgreSQL are in complaints_integration_test.go.

import (
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// complaintRouterAs mounts the real complaint routes behind a stub that plays AuthRequired for the given role.
func complaintRouterAs(t *testing.T, role string) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	secured := r.Group("/api", func(c *gin.Context) {
		c.Set("user_id", int64(7))
		c.Set("role", role)
		c.Next()
	})
	registerComplaintRoutes(secured, &ComplaintHandler{DB: unreachableDB(t)})
	return r
}

var goodComplaint = map[string]string{
	"category": "Water", "subject": "Leaking tap", "location": "Room 214", "description": "The tap leaks all night.",
}

func TestComplaintValidation(t *testing.T) {
	cases := []struct {
		name string
		req  CreateComplaintRequest
		want string
	}{
		{"valid", CreateComplaintRequest{"Water", "Leak", "Room 1", "Details"}, ""},
		{"location is optional", CreateComplaintRequest{"Water", "Leak", "  ", "Details"}, ""},
		{"empty category", CreateComplaintRequest{"", "Leak", "", "Details"}, "Category is required"},
		{"unknown category", CreateComplaintRequest{"Sports", "Leak", "", "Details"}, "valid category"},
		{"wrong-case category", CreateComplaintRequest{"water", "Leak", "", "Details"}, "valid category"},
		{"empty subject", CreateComplaintRequest{"Water", "  ", "", "Details"}, "Subject is required"},
		{"empty details", CreateComplaintRequest{"Water", "Leak", "", " \n "}, "Details are required"},
		{"long subject", CreateComplaintRequest{"Water", strings.Repeat("x", 81), "", "D"}, "at most 80"},
		{"long location", CreateComplaintRequest{"Water", "Leak", strings.Repeat("x", 61), "D"}, "at most 60"},
		{"long details", CreateComplaintRequest{"Water", "Leak", "", strings.Repeat("x", 2001)}, "at most 2000"},
	}
	for _, tc := range cases {
		req := tc.req
		cleanComplaintRequest(&req)
		got := validateComplaintRequest(req)
		if tc.want == "" && got != "" || tc.want != "" && !strings.Contains(got, tc.want) {
			t.Errorf("%s: got %q, want containing %q", tc.name, got, tc.want)
		}
	}
}

// Anyone without a token is rejected by the real router (real AuthRequired).
func TestComplaintsRequireLogin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := newRouter(unreachableDB(t), t.TempDir())
	for _, ep := range []struct{ method, path string }{
		{"POST", "/api/complaints"}, {"GET", "/api/complaints/my"},
		{"GET", "/api/admin/complaints"},
	} {
		if w := callJSON(router, ep.method, ep.path, goodComplaint); w.Code != http.StatusUnauthorized {
			t.Errorf("%s %s without a token: got %d, want 401", ep.method, ep.path, w.Code)
		}
	}
}

// Only students use the student endpoints; only Provost / Maintenance Admin use the admin ones.
func TestComplaintRoleChecks(t *testing.T) {
	studentEndpoints := []struct{ method, path string }{{"POST", "/api/complaints"}, {"GET", "/api/complaints/my"}}
	adminEndpoints := []struct{ method, path string }{{"GET", "/api/admin/complaints"}}

	for _, role := range []string{RoleProvost, RoleAdminMaintenance, RoleAdminDining, RoleAdminPayment, RoleStaff, RoleSecurity} {
		r := complaintRouterAs(t, role)
		for _, ep := range studentEndpoints {
			if w := callJSON(r, ep.method, ep.path, goodComplaint); w.Code != http.StatusForbidden {
				t.Errorf("%s %s %s: got %d, want 403", role, ep.method, ep.path, w.Code)
			}
		}
	}
	for _, role := range []string{RoleStudent, RoleAdminDining, RoleAdminPayment, RoleStaff, RoleSecurity} {
		r := complaintRouterAs(t, role)
		for _, ep := range adminEndpoints {
			if w := callJSON(r, ep.method, ep.path, nil); w.Code != http.StatusForbidden {
				t.Errorf("%s %s %s: got %d, want 403", role, ep.method, ep.path, w.Code)
			}
		}
	}
	// allowed roles pass authorization (the dead database then answers 500, not 403)
	for _, role := range []string{RoleProvost, RoleAdminMaintenance} {
		r := complaintRouterAs(t, role)
		if w := callJSON(r, "GET", "/api/admin/complaints", nil); w.Code == http.StatusForbidden {
			t.Errorf("%s may list all complaints, got 403", role)
		}
	}
	if w := callJSON(complaintRouterAs(t, RoleStudent), "GET", "/api/complaints/my", nil); w.Code == http.StatusForbidden {
		t.Errorf("student may list own complaints, got 403")
	}
}

// Bad input is rejected with 400 BEFORE the database is touched (the database here is unreachable).
func TestComplaintBadInputGets400(t *testing.T) {
	student := complaintRouterAs(t, RoleStudent)
	for i, body := range []map[string]string{
		{"category": "", "subject": "x", "description": "x"},
		{"category": "Sports", "subject": "x", "description": "x"},
		{"category": "Water", "subject": " ", "description": "x"},
		{"category": "Water", "subject": "x", "description": " "},
	} {
		if w := callJSON(student, "POST", "/api/complaints", body); w.Code != http.StatusBadRequest {
			t.Errorf("student POST bad[%d]: got %d, want 400", i, w.Code)
		}
	}
	if w := callJSON(student, "POST", "/api/complaints", nil); w.Code != http.StatusBadRequest {
		t.Errorf("student POST empty body: got %d, want 400", w.Code)
	}
}

// A failing database gives a clean 500 JSON error, never a crash or a leaked driver message.
func TestComplaintDatabaseErrors(t *testing.T) {
	for _, tc := range []struct {
		role, method, path string
		body               any
	}{
		{RoleStudent, "POST", "/api/complaints", goodComplaint},
		{RoleStudent, "GET", "/api/complaints/my", nil},
		{RoleProvost, "GET", "/api/admin/complaints", nil},
		{RoleStaff, "PUT", "/api/staff/complaints/1/status", map[string]string{"status": "Open"}},
	} {
		w := callJSON(complaintRouterAs(t, tc.role), tc.method, tc.path, tc.body)
		if w.Code != http.StatusInternalServerError {
			t.Errorf("%s %s with DB down: got %d, want 500", tc.method, tc.path, w.Code)
			continue
		}
		if strings.Contains(strings.ToLower(w.Body.String()), "refused") || strings.Contains(w.Body.String(), "127.0.0.1") {
			t.Errorf("%s %s leaks a database error: %s", tc.method, tc.path, w.Body.String())
		}
	}
}

// ---- assignment / staff status (no database needed) ----

func TestComplaintAssignmentRequireLogin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := newRouter(unreachableDB(t), t.TempDir())
	for _, ep := range []struct{ method, path string }{
		{"GET", "/api/admin/complaint-assignees"}, {"PUT", "/api/admin/complaints/1/assign"},
		{"GET", "/api/staff/complaints/my"}, {"PUT", "/api/staff/complaints/1/status"},
	} {
		if w := callJSON(router, ep.method, ep.path, map[string]any{"staff_id": 1, "status": "Open"}); w.Code != http.StatusUnauthorized {
			t.Errorf("%s %s without a token: got %d, want 401", ep.method, ep.path, w.Code)
		}
	}
}

// Assigning is for Provost / Maintenance Admin only; the staff endpoints are for Staff only.
func TestComplaintAssignmentRoleChecks(t *testing.T) {
	assignBody := map[string]any{"staff_id": 3}
	statusBody := map[string]string{"status": "Open"}

	for _, role := range []string{RoleStudent, RoleAdminDining, RoleAdminPayment, RoleStaff, RoleSecurity} {
		r := complaintRouterAs(t, role)
		if w := callJSON(r, "GET", "/api/admin/complaint-assignees", nil); w.Code != http.StatusForbidden {
			t.Errorf("%s list assignees: got %d, want 403", role, w.Code)
		}
		if w := callJSON(r, "PUT", "/api/admin/complaints/1/assign", assignBody); w.Code != http.StatusForbidden {
			t.Errorf("%s assign: got %d, want 403", role, w.Code)
		}
	}
	for _, role := range []string{RoleStudent, RoleProvost, RoleAdminMaintenance, RoleAdminDining, RoleAdminPayment, RoleSecurity} {
		r := complaintRouterAs(t, role)
		if w := callJSON(r, "GET", "/api/staff/complaints/my", nil); w.Code != http.StatusForbidden {
			t.Errorf("%s staff list: got %d, want 403", role, w.Code)
		}
		if w := callJSON(r, "PUT", "/api/staff/complaints/1/status", statusBody); w.Code != http.StatusForbidden {
			t.Errorf("%s staff status: got %d, want 403", role, w.Code)
		}
	}
	// allowed roles pass authorization (the dead database then answers 500, not 403)
	for _, role := range []string{RoleProvost, RoleAdminMaintenance} {
		if w := callJSON(complaintRouterAs(t, role), "GET", "/api/admin/complaint-assignees", nil); w.Code == http.StatusForbidden {
			t.Errorf("%s may list assignees, got 403", role)
		}
	}
	if w := callJSON(complaintRouterAs(t, RoleStaff), "GET", "/api/staff/complaints/my", nil); w.Code == http.StatusForbidden {
		t.Errorf("staff may list assigned complaints, got 403")
	}
}

func TestComplaintAssignmentBadInputGets400(t *testing.T) {
	for _, role := range []string{RoleProvost, RoleAdminMaintenance} {
		admin := complaintRouterAs(t, role)
		for i, body := range []map[string]any{{}, {"staff_id": 0}, {"staff_id": -1}, {"staff_id": "x"}} {
			if w := callJSON(admin, "PUT", "/api/admin/complaints/1/assign", body); w.Code != http.StatusBadRequest {
				t.Errorf("%s assign bad[%d]: got %d, want 400", role, i, w.Code)
			}
		}
		for _, id := range []string{"abc", "0", "-3"} {
			if w := callJSON(admin, "PUT", "/api/admin/complaints/"+id+"/assign", map[string]any{"staff_id": 3}); w.Code != http.StatusBadRequest {
				t.Errorf("%s assign id %q: got %d, want 400", role, id, w.Code)
			}
		}
	}
	staff := complaintRouterAs(t, RoleStaff)
	// Genuinely invalid statuses. (A lowercase "open" is NOT invalid: it is normalised to "Open".)
	// The database here is unreachable, so a 400 also proves it is rejected before any database call.
	for i, body := range []map[string]string{{}, {"status": ""}, {"status": "  "}, {"status": "Closed"},
		{"status": "In Progress"}, {"status": "reopened"}, {"status": "Pending Open"}} {
		if w := callJSON(staff, "PUT", "/api/staff/complaints/1/status", body); w.Code != http.StatusBadRequest {
			t.Errorf("staff status bad[%d] %v: got %d, want 400", i, body, w.Code)
		}
	}
	// Valid spellings in any case or with spaces pass validation and only then reach the (dead) database: 500, never 400/403.
	for _, v := range []string{"pending", "open", "resolved", "PENDING", "Open", " rEsOlVeD "} {
		if w := callJSON(staff, "PUT", "/api/staff/complaints/1/status", map[string]string{"status": v}); w.Code != http.StatusInternalServerError {
			t.Errorf("staff status %q should be valid and reach the database (500), got %d", v, w.Code)
		}
	}
	if w := callJSON(staff, "PUT", "/api/staff/complaints/abc/status", map[string]string{"status": "Open"}); w.Code != http.StatusBadRequest {
		t.Errorf("staff status bad id: got %d, want 400", w.Code)
	}
}

func TestStatusHelpers(t *testing.T) {
	for in, want := range map[string]string{"pending": "Pending", " OPEN ": "Open", "Resolved": "Resolved", "RESOLVED": "Resolved",
		"Pending\n": "Pending", "closed": "", "": "", "In Progress": ""} {
		if got := canonicalStatus(in); got != want {
			t.Errorf("canonicalStatus(%q) = %q, want %q", in, got, want)
		}
	}
	for _, m := range [][2]string{{"Pending", "Pending"}, {"Pending", "Open"}, {"Open", "Open"}, {"Open", "Resolved"}, {"Resolved", "Resolved"}} {
		if !statusMoveAllowed(m[0], m[1]) {
			t.Errorf("%v should be allowed", m)
		}
	}
	for _, m := range [][2]string{{"Pending", "Resolved"}, {"Open", "Pending"}, {"Resolved", "Open"}, {"Resolved", "Pending"}} {
		if statusMoveAllowed(m[0], m[1]) {
			t.Errorf("%v should be refused", m)
		}
	}
}

// Provost and Maintenance Admin have no way to change a status: the old admin endpoint is gone and the
// staff endpoint refuses them (403), with the database never touched.
func TestAdminsCannotChangeStatus(t *testing.T) {
	for _, role := range []string{RoleProvost, RoleAdminMaintenance, RoleStudent} {
		r := complaintRouterAs(t, role)
		if w := callJSON(r, "PUT", "/api/admin/complaints/1", map[string]string{"status": "Resolved", "response": "x"}); w.Code != http.StatusNotFound && w.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s PUT /api/admin/complaints/1: got %d, want the route to be gone (404/405)", role, w.Code)
		}
		if w := callJSON(r, "PUT", "/api/staff/complaints/1/status", map[string]string{"status": "Resolved"}); w.Code != http.StatusForbidden {
			t.Errorf("%s PUT staff status: got %d, want 403", role, w.Code)
		}
	}
}
