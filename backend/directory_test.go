package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDirectoryAPIAndStudentAdminList(t *testing.T) {
	e := newTestEnv(t)
	const pw = "Passw0rd!"
	studentID := e.addUser("test_dir_student", RoleStudent, pw, "B-214")
	e.addUser("test_dir_provost", RoleProvost, pw, "")
	e.addUser("test_dir_staff", RoleStaff, pw, "")
	e.addUser("test_dir_security", RoleSecurity, pw, "")
	e.addUser("test_dir_maint", RoleAdminMaintenance, pw, "")
	studentToken, _ := e.login("test_dir_student", pw)
	provostToken, _ := e.login("test_dir_provost", pw)

	t.Run("directory requires login", func(t *testing.T) {
		expect(t, "anonymous directory", e.do("GET", "/api/directory", "", "", nil), 401)
	})

	t.Run("directory returns real people and limits student contact details", func(t *testing.T) {
		r := e.do("GET", "/api/directory", studentToken, "", nil)
		expect(t, "directory", r, 200)
		var body struct {
			People []DirectoryEntry `json:"people"`
			Total  int              `json:"total"`
		}
		if err := json.Unmarshal(r.body, &body); err != nil {
			t.Fatal(err)
		}
		if body.Total != len(body.People) || len(body.People) < 5 {
			t.Fatalf("unexpected directory result: %s", r.body)
		}
		foundStudent, foundProvost, foundStaff := false, false, false
		for _, person := range body.People {
			switch {
			case person.RegistrationNumber == "test_dir_student":
				foundStudent = true
				if person.Kind != "Student" || person.RoomNumber != "B-214" || person.Phone != "" {
					t.Errorf("student directory record leaks or misses fields: %+v", person)
				}
			case person.Role == RoleProvost && person.Kind == "Authority":
				foundProvost = true
			case person.Role == RoleStaff && person.Kind == "Staff":
				foundStaff = true
				if person.Phone == "" {
					t.Error("staff contact phone should be present in the directory")
				}
			}
		}
		if !foundStudent || !foundProvost || !foundStaff {
			t.Errorf("directory grouping missing records: student=%v provost=%v staff=%v", foundStudent, foundProvost, foundStaff)
		}
		raw := strings.ToLower(string(r.body))
		for _, forbidden := range []string{"password_hash", "token_version", "email"} {
			if strings.Contains(raw, forbidden) {
				t.Errorf("directory response contains forbidden field %q", forbidden)
			}
		}
	})

	t.Run("only Provost can see detailed student management list", func(t *testing.T) {
		expect(t, "student denied", e.do("GET", "/api/admin/students", studentToken, "", nil), 403)
		expect(t, "anonymous denied", e.do("GET", "/api/admin/students", "", "", nil), 401)
		r := e.do("GET", "/api/admin/students", provostToken, "", nil)
		expect(t, "provost list", r, 200)
		var body struct {
			Students []StudentDirectoryAccount `json:"students"`
			Total    int                       `json:"total"`
		}
		if err := json.Unmarshal(r.body, &body); err != nil {
			t.Fatal(err)
		}
		if body.Total != len(body.Students) || len(body.Students) != 1 || body.Students[0].ID != studentID {
			t.Fatalf("unexpected student admin list: %s", r.body)
		}
	})
}
