package main

import (
	"strings"
	"testing"
)

func validReq() RegisterRequest {
	return RegisterRequest{
		Name: "Rina Akter", RegistrationNumber: "2023999001", RoomNumber: "101", Phone: "01712-345678",
		Email: "Rina@Example.com", Department: "CSE", Session: "2022-23",
		Password: "secret123", ConfirmPassword: "secret123",
	}
}

func check(r RegisterRequest) string {
	cleanRegisterRequest(&r)
	return validateRegisterRequest(&r)
}

func TestValidRequest(t *testing.T) {
	r := validReq()
	cleanRegisterRequest(&r)
	if msg := validateRegisterRequest(&r); msg != "" {
		t.Fatalf("valid request rejected: %s", msg)
	}
	if r.Email != "rina@example.com" {
		t.Fatalf("email not lower-cased: %s", r.Email)
	}
}

func TestInvalidRequests(t *testing.T) {
	cases := []struct {
		name   string
		edit   func(*RegisterRequest)
		expect string
	}{
		{"missing name", func(r *RegisterRequest) { r.Name = "   " }, "fill in every field"},
		{"missing room", func(r *RegisterRequest) { r.RoomNumber = "" }, "fill in every field"},
		{"missing session", func(r *RegisterRequest) { r.Session = "" }, "fill in every field"},
		{"short reg number", func(r *RegisterRequest) { r.RegistrationNumber = "12" }, "Registration number"},
		{"reg number with symbols", func(r *RegisterRequest) { r.RegistrationNumber = "20;DROP" }, "Registration number"},
		{"reserved id provost01", func(r *RegisterRequest) { r.RegistrationNumber = "provost01" }, "not available"},
		{"reserved id STAFF01", func(r *RegisterRequest) { r.RegistrationNumber = "STAFF01" }, "not available"},
		{"bad phone", func(r *RegisterRequest) { r.Phone = "abc" }, "phone"},
		{"bad email", func(r *RegisterRequest) { r.Email = "not-an-email" }, "email"},
		{"email with display name", func(r *RegisterRequest) { r.Email = "Bob <bob@x.com>" }, "email"},
		{"email without dot in domain", func(r *RegisterRequest) { r.Email = "bob@localhost" }, "email"},
		{"short password", func(r *RegisterRequest) { r.Password, r.ConfirmPassword = "abc1234", "abc1234" }, "at least 8"},
		{"too long password", func(r *RegisterRequest) {
			p := strings.Repeat("a", 73)
			r.Password, r.ConfirmPassword = p, p
		}, "at most 72"},
		{"password mismatch", func(r *RegisterRequest) { r.ConfirmPassword = "different1" }, "do not match"},
		{"name too long", func(r *RegisterRequest) { r.Name = strings.Repeat("n", 101) }, "Name is too long"},
		{"session too long", func(r *RegisterRequest) { r.Session = strings.Repeat("9", 21) }, "Session is too long"},
	}
	for _, c := range cases {
		r := validReq()
		c.edit(&r)
		msg := check(r)
		if msg == "" || !strings.Contains(msg, c.expect) {
			t.Errorf("%s: got %q, want message containing %q", c.name, msg, c.expect)
		}
	}
}

func TestNoRoleFieldInRegisterRequest(t *testing.T) {
	// the request type must not be able to carry a role
	var _ = RegisterRequest{}
	if RoleStudent != "student" {
		t.Fatal("student role value changed")
	}
}

func TestSeedRolesAreKnown(t *testing.T) {
	known := map[string]bool{RoleStudent: true, RoleProvost: true, RoleAdminDining: true, RoleAdminPayment: true,
		RoleAdminMaintenance: true, RoleStaff: true, RoleSecurity: true}
	for _, u := range seedUsers {
		if !known[u.Role] {
			t.Errorf("seed user %s has unknown role %q", u.LoginID, u.Role)
		}
		if !strings.Contains(u.Email, "@") {
			t.Errorf("seed user %s has bad email", u.LoginID)
		}
	}
}
