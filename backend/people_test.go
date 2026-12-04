package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func validPersonnelReq() CreatePersonnelRequest {
	return CreatePersonnelRequest{
		Name:               "Abdul Karim",
		RegistrationNumber: "staff01",
		Phone:              "01811-222001",
		Email:              "karim@example.com",
		Role:               RoleStaff,
		Password:           "StrongPass123",
		ConfirmPassword:    "StrongPass123",
	}
}

func validatePersonnelForTest(req CreatePersonnelRequest) string {
	cleanPersonnelRequest(&req)
	return validatePersonnelRequest(req)
}

func TestValidPersonnelRequestsForEveryAllowedRole(t *testing.T) {
	roles := []string{RoleStaff, RoleSecurity, RoleAdminDining, RoleAdminPayment, RoleAdminMaintenance}
	for _, role := range roles {
		req := validPersonnelReq()
		req.Role = role
		if message := validatePersonnelForTest(req); message != "" {
			t.Errorf("role %q should be valid, got %q", role, message)
		}
	}
}

func TestPersonnelRequestValidation(t *testing.T) {
	cases := []struct {
		name string
		edit func(*CreatePersonnelRequest)
		want string
	}{
		{"missing name", func(r *CreatePersonnelRequest) { r.Name = "" }, "every field"},
		{"invalid login ID", func(r *CreatePersonnelRequest) { r.RegistrationNumber = "bad id!" }, "Login ID"},
		{"invalid phone", func(r *CreatePersonnelRequest) { r.Phone = "phone" }, "phone"},
		{"invalid email", func(r *CreatePersonnelRequest) { r.Email = "not-an-email" }, "email"},
		{"student role cannot be assigned", func(r *CreatePersonnelRequest) { r.Role = RoleStudent }, "personnel role"},
		{"Provost role cannot be assigned", func(r *CreatePersonnelRequest) { r.Role = RoleProvost }, "personnel role"},
		{"unknown role cannot be assigned", func(r *CreatePersonnelRequest) { r.Role = "super_admin" }, "personnel role"},
		{"short password", func(r *CreatePersonnelRequest) { r.Password = "short"; r.ConfirmPassword = "short" }, "at least 8"},
		{"long password", func(r *CreatePersonnelRequest) {
			r.Password = strings.Repeat("x", 73)
			r.ConfirmPassword = r.Password
		}, "at most 72"},
		{"password mismatch", func(r *CreatePersonnelRequest) { r.ConfirmPassword = "DifferentPass123" }, "do not match"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := validPersonnelReq()
			tc.edit(&req)
			message := validatePersonnelForTest(req)
			if message == "" || !strings.Contains(strings.ToLower(message), strings.ToLower(tc.want)) {
				t.Fatalf("got validation message %q, want it to contain %q", message, tc.want)
			}
		})
	}
}

func TestPeoplePOSTRouteAllowsOnlyProvost(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	secured := router.Group("/api")
	secured.Use(func(c *gin.Context) {
		c.Set("role", c.GetHeader("X-Test-Role"))
		c.Next()
	})
	registerPeopleRoutes(secured, &PeopleHandler{})

	roles := []string{
		RoleProvost, RoleStudent, RoleStaff, RoleSecurity,
		RoleAdminDining, RoleAdminPayment, RoleAdminMaintenance, "unknown",
	}
	for _, role := range roles {
		req := httptest.NewRequest(http.MethodPost, "/api/admin/people", strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-Role", role)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		want := http.StatusForbidden
		if role == RoleProvost {
			// Provost reaches the handler; an empty body is then rejected by validation.
			want = http.StatusBadRequest
		}
		if rec.Code != want {
			t.Errorf("role %q: got HTTP %d, want %d (body: %s)", role, rec.Code, want, rec.Body.String())
		}
	}
}

func TestPeopleGETRouteRejectsNonProvostRoles(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	secured := router.Group("/api")
	secured.Use(func(c *gin.Context) {
		c.Set("role", c.GetHeader("X-Test-Role"))
		c.Next()
	})
	registerPeopleRoutes(secured, &PeopleHandler{})

	roles := []string{RoleStudent, RoleStaff, RoleSecurity, RoleAdminDining, RoleAdminPayment, RoleAdminMaintenance, "unknown"}
	for _, role := range roles {
		req := httptest.NewRequest(http.MethodGet, "/api/admin/people", nil)
		req.Header.Set("X-Test-Role", role)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("role %q: got HTTP %d, want %d", role, rec.Code, http.StatusForbidden)
		}
	}
}
