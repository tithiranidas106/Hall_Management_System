
package main

import (
	"net/mail"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Column sizes of the existing users table (see schema.sql).
const (
	maxName    = 100
	maxRegNo   = 50
	maxRoom    = 20
	maxPhone   = 20
	maxEmail   = 150
	maxDept    = 100
	maxSession = 20

	minPassword = 8
	maxPassword = 72 // bcrypt only uses the first 72 bytes and rejects longer input
)

var (
	regNoRe = regexp.MustCompile(`^[0-9A-Za-z-]{4,50}$`)
	phoneRe = regexp.MustCompile(`^\+?[0-9-]{7,20}$`)
)

// Approved departments available in the student registration form.
var allowedDepartments = map[string]bool{
	"Anthropology":                              true,
	"Architecture":                              true,
	"Bangla":                                    true,
	"Biochemistry and Molecular Biology":        true,
	"Business Administration":                  true,
	"Chemical Engineering & Polymer Science":    true,
	"Chemistry":                                 true,
	"Civil & Environmental Engineering":         true,
	"Computer Science & Engineering":             true,
	"Economics":                                 true,
	"Electrical & Electronic Engineering":        true,
	"English":                                   true,
	"Food Engineering & Tea Technology":          true,
	"Forestry & Environmental Science":           true,
	"Genetic Engineering & Biotechnology":        true,
	"Geography and Environment":                  true,
	"Industrial & Production Engineering":         true,
	"Mathematics":                                true,
	"Mechanical Engineering":                     true,
	"Oceanography":                               true,
	"Petroleum & Mining Engineering":             true,
	"Physics":                                    true,
	"Political Studies":                          true,
	"Public Administration":                     true,
	"Social Work":                                true,
	"Sociology":                                  true,
	"Statistics":                                 true,
}

// cleanRegisterRequest trims every text field and lower-cases the e-mail address.
func cleanRegisterRequest(r *RegisterRequest) {
	r.Name = strings.TrimSpace(r.Name)
	r.RegistrationNumber = strings.TrimSpace(r.RegistrationNumber)
	r.RoomNumber = strings.TrimSpace(r.RoomNumber)
	r.Phone = strings.ReplaceAll(strings.TrimSpace(r.Phone), " ", "")
	r.Email = strings.ToLower(strings.TrimSpace(r.Email))
	r.Department = strings.TrimSpace(r.Department)
	r.Session = strings.TrimSpace(r.Session)
}

// validateRegisterRequest returns a user-readable message for the first problem found,
// or "" when the request is valid. Call cleanRegisterRequest first.
func validateRegisterRequest(r *RegisterRequest) string {
	switch {
	case r.Name == "" || r.RegistrationNumber == "" || r.RoomNumber == "" || r.Phone == "" ||
		r.Email == "" || r.Department == "" || r.Session == "" || r.Password == "" || r.ConfirmPassword == "":
		return "Please fill in every field."
	case utf8.RuneCountInString(r.Name) > maxName:
		return "Name is too long."
	case !regNoRe.MatchString(r.RegistrationNumber):
		return "Registration number may contain only letters, numbers and hyphens (4 to 50 characters)."
	case isReservedLoginID(r.RegistrationNumber):
		return "This registration number is not available."
	case utf8.RuneCountInString(r.RoomNumber) > maxRoom:
		return "Room number is too long."
	case !phoneRe.MatchString(r.Phone):
		return "Enter a valid phone number."
	case !validEmail(r.Email):
		return "Enter a valid email address."
	case utf8.RuneCountInString(r.Department) > maxDept:
		return "Department is too long."
	case !allowedDepartments[r.Department]:
		return "Please select a valid department."
	case utf8.RuneCountInString(r.Session) > maxSession:
		return "Session is too long."
	case len(r.Password) < minPassword:
		return "Password must be at least 8 characters."
	case len(r.Password) > maxPassword:
		return "Password must be at most 72 characters."
	case r.Password != r.ConfirmPassword:
		return "Passwords do not match."
	}
	return ""
}

func validEmail(e string) bool {
	if len(e) > maxEmail {
		return false
	}
	a, err := mail.ParseAddress(e)
	if err != nil || a.Address != e {
		return false
	}
	at := strings.LastIndex(e, "@")
	return at > 0 && strings.Contains(e[at+1:], ".")
}

// isReservedLoginID reserves the default Provost login ID from public student registration.
func isReservedLoginID(id string) bool {
	for _, u := range seedUsers {
		if strings.EqualFold(u.LoginID, id) {
			return true
		}
	}
	return false
}
