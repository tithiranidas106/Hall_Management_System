package main

// Complaint box tests against real PostgreSQL (skipped unless TEST_DATABASE_URL is set; see
// integration_test.go). Complaints created here have subjects starting with "test_" and are removed afterwards.

import (
	"fmt"
	"net/http"
	"testing"
)

func complaintFrom(t *testing.T, r resp) map[string]any {
	t.Helper()
	c, _ := r.json()["complaint"].(map[string]any)
	if c == nil {
		t.Fatalf("response has no complaint: %s", r.body)
	}
	return c
}

func complaintIDs(r resp) map[int64]bool {
	ids := map[int64]bool{}
	list, _ := r.json()["complaints"].([]any)
	for _, item := range list {
		ids[int64(item.(map[string]any)["id"].(float64))] = true
	}
	return ids
}

func TestComplaintsAPI(t *testing.T) {
	e := newTestEnv(t)
	clean := func() { e.db.Exec(`DELETE FROM public.complaints WHERE subject LIKE 'test\_%'`) }
	clean()
	t.Cleanup(clean)

	const pw = "Passw0rd!"
	aliceID := e.addUser("test_c_alice", RoleStudent, pw, "214")
	e.addUser("test_c_bob", RoleStudent, pw, "305")
	e.addUser("test_c_prov", RoleProvost, pw, "")
	e.addUser("test_c_maint", RoleAdminMaintenance, pw, "")
	e.addUser("test_c_dine", RoleAdminDining, pw, "")
	e.addUser("test_c_staff", RoleStaff, pw, "")
	alice, _ := e.login("test_c_alice", pw)
	bob, _ := e.login("test_c_bob", pw)
	prov, _ := e.login("test_c_prov", pw)
	maint, _ := e.login("test_c_maint", pw)
	dine, _ := e.login("test_c_dine", pw)
	staff, _ := e.login("test_c_staff", pw)

	// no token
	expect(t, "submit without token", e.js("POST", "/api/complaints", "", goodComplaint), http.StatusUnauthorized)
	expect(t, "admin list without token", e.js("GET", "/api/admin/complaints", "", nil), http.StatusUnauthorized)

	// a student submits; the owner comes from the token, never from the body; it starts as Pending
	r := e.js("POST", "/api/complaints", alice, map[string]any{
		"category": "Water", "subject": "test_ Leaking tap", "location": "Room 214", "description": "Leaks all night.",
		"student_id": 999999, "status": "Resolved", "response": "hacked", "admin_response": "hacked"})
	expect(t, "alice submit", r, http.StatusCreated)
	c1 := complaintFrom(t, r)
	id1 := int64(c1["id"].(float64))
	if c1["status"] != "Pending" || c1["response"] != "" || c1["student_name"] != "Name test_c_alice" || c1["student_room"] != "214" {
		t.Errorf("new complaint should be Pending, owned by alice, with no response: %s", r.body)
	}
	var owner int64
	e.db.QueryRow(`SELECT student_id FROM public.complaints WHERE id = $1`, id1).Scan(&owner)
	if owner != aliceID {
		t.Errorf("owner should be alice (%d), got %d", aliceID, owner)
	}

	// location is optional
	r = e.js("POST", "/api/complaints", bob, map[string]string{"category": "Electricity", "subject": "test_ Fan", "description": "Not working"})
	expect(t, "bob submit without location", r, http.StatusCreated)
	id2 := int64(complaintFrom(t, r)["id"].(float64))

	// only students submit
	for name, tok := range map[string]string{"provost": prov, "maintenance admin": maint, "dining admin": dine, "staff": staff} {
		expect(t, name+" submit", e.js("POST", "/api/complaints", tok, goodComplaint), http.StatusForbidden)
		expect(t, name+" own list", e.js("GET", "/api/complaints/my", tok, nil), http.StatusForbidden)
	}

	// validation
	expect(t, "no subject", e.js("POST", "/api/complaints", alice, map[string]string{"category": "Water", "subject": " ", "description": "x"}), http.StatusBadRequest)
	expect(t, "no details", e.js("POST", "/api/complaints", alice, map[string]string{"category": "Water", "subject": "test_ x", "description": " "}), http.StatusBadRequest)
	expect(t, "bad category", e.js("POST", "/api/complaints", alice, map[string]string{"category": "Sports", "subject": "test_ x", "description": "x"}), http.StatusBadRequest)

	// students see only their own complaints
	mine := complaintIDs(e.js("GET", "/api/complaints/my", alice, nil))
	if !mine[id1] || mine[id2] {
		t.Errorf("alice should see only her own complaint, got %v", mine)
	}
	theirs := complaintIDs(e.js("GET", "/api/complaints/my", bob, nil))
	if !theirs[id2] || theirs[id1] {
		t.Errorf("bob should see only his own complaint, got %v", theirs)
	}

	// students and other admins cannot see all complaints
	for name, tok := range map[string]string{"student": alice, "dining admin": dine, "staff": staff} {
		expect(t, name+" list all", e.js("GET", "/api/admin/complaints", tok, nil), http.StatusForbidden)
	}

	// Provost and Maintenance Admin see every student's complaints, newest first, with student details
	for name, tok := range map[string]string{"provost": prov, "maintenance admin": maint} {
		r = e.js("GET", "/api/admin/complaints", tok, nil)
		expect(t, name+" list all", r, http.StatusOK)
		all := complaintIDs(r)
		if !all[id1] || !all[id2] {
			t.Errorf("%s should see both complaints, got %v", name, all)
		}
	}

	// Provost and Maintenance Admin cannot change a status: the old admin endpoint is gone
	url1 := fmt.Sprintf("/api/admin/complaints/%d", id1)
	for name, tok := range map[string]string{"provost": prov, "maintenance admin": maint, "student": alice} {
		r = e.js("PUT", url1, tok, map[string]string{"status": "Resolved", "response": "x"})
		if r.code != http.StatusNotFound && r.code != http.StatusMethodNotAllowed {
			t.Errorf("%s PUT %s: got %d, want the route to be gone", name, url1, r.code)
		}
	}
	var status string
	e.db.QueryRow(`SELECT status FROM public.complaints WHERE id = $1`, id1).Scan(&status)
	if status != "Pending" {
		t.Errorf("a direct admin request must not change the status, got %s", status)
	}

	// the database itself refuses an unknown status, and a lowercase one
	for _, bad := range []string{"Closed", "open", "pending"} {
		if _, err := e.db.Exec(`UPDATE public.complaints SET status = $1 WHERE id = $2`, bad, id1); err == nil {
			t.Errorf("the status CHECK constraint should reject %q", bad)
		}
	}
}

// An old complaints table (lowercase statuses and constraint) is repaired by schema.sql with every row kept,
// so Staff can change statuses. This is the root cause of "Could not update the status".
func TestLegacyStatusMigration(t *testing.T) {
	e := newTestEnv(t)
	clean := func() { e.db.Exec(`DELETE FROM public.complaints WHERE subject LIKE 'test\_%'`) }
	clean()
	t.Cleanup(func() {
		clean()
		e.db.Exec(schemaSQL) // leave the canonical constraint in place
	})
	const pw = "Passw0rd!"
	e.addUser("test_m_alice", RoleStudent, pw, "1")
	staffID := e.addUser("test_m_staff", RoleStaff, pw, "")
	staff, _ := e.login("test_m_staff", pw)

	// recreate the old situation: lowercase constraint + lowercase rows (one assigned to the staff member)
	for _, q := range []string{
		`ALTER TABLE public.complaints DROP CONSTRAINT IF EXISTS complaints_status_check`,
		`ALTER TABLE public.complaints ADD CONSTRAINT complaints_status_check CHECK (status IN ('pending','open','resolved')) NOT VALID`,
	} {
		if _, err := e.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	var id int64
	if err := e.db.QueryRow(`INSERT INTO public.complaints (category, subject, description, status, assigned_to)
		VALUES ('Water', 'test_ legacy', 'x', 'pending', $1) RETURNING id`, staffID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	url := fmt.Sprintf("/api/staff/complaints/%d/status", id)
	if r := e.js("PUT", url, staff, map[string]string{"status": "Open"}); r.code != http.StatusInternalServerError {
		t.Fatalf("expected the legacy constraint to make the update fail with 500, got %d: %s", r.code, r.body)
	}

	// start-up applies schema.sql: the row is kept, assigned, and now 'Pending'
	if _, err := e.db.Exec(schemaSQL); err != nil {
		t.Fatal(err)
	}
	var st string
	var assigned int64
	e.db.QueryRow(`SELECT status, assigned_to FROM public.complaints WHERE id = $1`, id).Scan(&st, &assigned)
	if st != "Pending" || assigned != staffID {
		t.Errorf("row should be kept as Pending and still assigned, got %q / %d", st, assigned)
	}
	expect(t, "staff opens it", e.js("PUT", url, staff, map[string]string{"status": "open"}), http.StatusOK)
	r := e.js("GET", "/api/staff/complaints/my", staff, nil)
	if list := r.json()["complaints"].([]any); len(list) != 1 || list[0].(map[string]any)["status"] != "Open" {
		t.Errorf("staff should see the saved status Open: %s", r.body)
	}
}

// Deleting the student's account keeps the complaint (student_id becomes NULL).
func TestComplaintSurvivesStudentDeletion(t *testing.T) {
	e := newTestEnv(t)
	clean := func() { e.db.Exec(`DELETE FROM public.complaints WHERE subject LIKE 'test\_%'`) }
	clean()
	t.Cleanup(clean)
	const pw = "Passw0rd!"
	uid := e.addUser("test_c_gone", RoleStudent, pw, "100")
	e.addUser("test_c_prov2", RoleProvost, pw, "")
	stu, _ := e.login("test_c_gone", pw)
	prov, _ := e.login("test_c_prov2", pw)
	expect(t, "submit", e.js("POST", "/api/complaints", stu, map[string]string{"category": "Other", "subject": "test_ orphan", "description": "x"}), http.StatusCreated)
	if _, err := e.db.Exec(`DELETE FROM public.users WHERE id = $1`, uid); err != nil {
		t.Fatal(err)
	}
	r := e.js("GET", "/api/admin/complaints", prov, nil)
	expect(t, "list", r, http.StatusOK)
	found := false
	for _, item := range r.json()["complaints"].([]any) {
		m := item.(map[string]any)
		if m["subject"] == "test_ orphan" {
			found = true
			if m["student_name"] != "Former student" {
				t.Errorf("deleted student should show as Former student: %v", m)
			}
		}
	}
	if !found {
		t.Error("complaint should survive the student's deletion")
	}
}

// Assignment workflow against real PostgreSQL: who may assign / reassign, that only Staff can be
// assigned, and that Staff can change the status of their own assigned complaints and nothing else.
func TestComplaintAssignmentWorkflow(t *testing.T) {
	e := newTestEnv(t)
	clean := func() { e.db.Exec(`DELETE FROM public.complaints WHERE subject LIKE 'test\_%'`) }
	clean()
	t.Cleanup(clean)

	const pw = "Passw0rd!"
	e.addUser("test_a_alice", RoleStudent, pw, "214")
	provID := e.addUser("test_a_prov", RoleProvost, pw, "")
	maintID := e.addUser("test_a_maint", RoleAdminMaintenance, pw, "")
	e.addUser("test_a_dine", RoleAdminDining, pw, "")
	s1 := e.addUser("test_a_staff1", RoleStaff, pw, "")
	s2 := e.addUser("test_a_staff2", RoleStaff, pw, "")
	secID := e.addUser("test_a_sec", RoleSecurity, pw, "")
	alice, _ := e.login("test_a_alice", pw)
	prov, _ := e.login("test_a_prov", pw)
	maint, _ := e.login("test_a_maint", pw)
	dine, _ := e.login("test_a_dine", pw)
	staff1, _ := e.login("test_a_staff1", pw)
	staff2, _ := e.login("test_a_staff2", pw)

	r := e.js("POST", "/api/complaints", alice, goodComplaintWithSubject("test_ assign me"))
	expect(t, "submit", r, http.StatusCreated)
	c := complaintFrom(t, r)
	id := int64(c["id"].(float64))
	if c["assigned_to"] != nil || c["assigned_to_name"] != "" {
		t.Errorf("a new complaint is unassigned: %s", r.body)
	}
	assignURL := fmt.Sprintf("/api/admin/complaints/%d/assign", id)
	statusURL := fmt.Sprintf("/api/staff/complaints/%d/status", id)

	// the assignee list holds Staff accounts only
	r = e.js("GET", "/api/admin/complaint-assignees", prov, nil)
	expect(t, "assignees", r, http.StatusOK)
	got := map[int64]bool{}
	for _, item := range r.json()["staff"].([]any) {
		got[int64(item.(map[string]any)["id"].(float64))] = true
	}
	if !got[s1] || !got[s2] || got[provID] || got[maintID] || got[secID] {
		t.Errorf("assignees should be staff only, got %v", got)
	}
	for name, tok := range map[string]string{"student": alice, "dining admin": dine, "staff": staff1} {
		expect(t, name+" assignees", e.js("GET", "/api/admin/complaint-assignees", tok, nil), http.StatusForbidden)
		expect(t, name+" assign", e.js("PUT", assignURL, tok, map[string]any{"staff_id": s1}), http.StatusForbidden)
	}

	// only Staff accounts can be assigned (validated on the server)
	for name, target := range map[string]int64{"provost": provID, "student": 0, "security": secID, "missing user": 999999999} {
		expect(t, "assign to "+name, e.js("PUT", assignURL, prov, map[string]any{"staff_id": target}), http.StatusBadRequest)
	}
	expect(t, "missing complaint", e.js("PUT", "/api/admin/complaints/999999999/assign", prov, map[string]any{"staff_id": s1}), http.StatusNotFound)

	// Provost assigns; the assigner and time come from the token / clock
	r = e.js("PUT", assignURL, prov, map[string]any{"staff_id": s1, "assigned_by": 999999})
	expect(t, "provost assigns", r, http.StatusOK)
	c = complaintFrom(t, r)
	if c["assigned_to_name"] != "Name test_a_staff1" || c["assigned_by"] != "Name test_a_prov" || c["assigned_at"] == nil || c["status"] != "Pending" {
		t.Errorf("unexpected assignment result: %s", r.body)
	}
	var by int64
	e.db.QueryRow(`SELECT assigned_by FROM public.complaints WHERE id = $1`, id).Scan(&by)
	if by != provID {
		t.Errorf("assigned_by should be the provost (%d), got %d", provID, by)
	}

	// the student sees who it is assigned to
	r = e.js("GET", "/api/complaints/my", alice, nil)
	if list := r.json()["complaints"].([]any); len(list) != 1 || list[0].(map[string]any)["assigned_to_name"] != "Name test_a_staff1" {
		t.Errorf("student should see the assigned staff name: %s", r.body)
	}

	// Staff sees only their own; staff2 sees nothing
	if ids := complaintIDs(e.js("GET", "/api/staff/complaints/my", staff1, nil)); !ids[id] {
		t.Errorf("staff1 should see the complaint, got %v", ids)
	}
	if ids := complaintIDs(e.js("GET", "/api/staff/complaints/my", staff2, nil)); ids[id] {
		t.Errorf("staff2 must not see staff1's complaint, got %v", ids)
	}
	for name, tok := range map[string]string{"student": alice, "provost": prov, "maintenance admin": maint} {
		expect(t, name+" staff list", e.js("GET", "/api/staff/complaints/my", tok, nil), http.StatusForbidden)
	}

	// Staff moves their own complaint Pending -> Open -> Resolved; any spelling of the status is accepted
	expect(t, "skip Open", e.js("PUT", statusURL, staff1, map[string]string{"status": "Resolved"}), http.StatusBadRequest)
	for _, step := range [][2]string{{"open", "Open"}, {" RESOLVED ", "Resolved"}, {"Resolved", "Resolved"}} {
		r = e.js("PUT", statusURL, staff1, map[string]any{"status": step[0], "assigned_to": s2, "response": "hacked"})
		expect(t, "staff1 sets "+step[0], r, http.StatusOK)
		c = complaintFrom(t, r)
		if c["status"] != step[1] || c["assigned_to_name"] != "Name test_a_staff1" || c["response"] != "" {
			t.Errorf("staff should change only the status: %s", r.body)
		}
	}
	expect(t, "backwards", e.js("PUT", statusURL, staff1, map[string]string{"status": "Open"}), http.StatusBadRequest)
	expect(t, "staff bad status", e.js("PUT", statusURL, staff1, map[string]string{"status": "Closed"}), http.StatusBadRequest)

	// the student sees the updated status
	r = e.js("GET", "/api/complaints/my", alice, nil)
	if list := r.json()["complaints"].([]any); len(list) != 1 || list[0].(map[string]any)["status"] != "Resolved" {
		t.Errorf("student should see the updated status: %s", r.body)
	}

	// Staff cannot touch someone else's complaint, and nobody else may use the staff endpoint
	expect(t, "staff2 sets status", e.js("PUT", statusURL, staff2, map[string]string{"status": "Resolved"}), http.StatusForbidden)
	expect(t, "staff missing complaint", e.js("PUT", "/api/staff/complaints/999999999/status", staff1, map[string]string{"status": "Open"}), http.StatusNotFound)
	for name, tok := range map[string]string{"student": alice, "provost": prov, "maintenance admin": maint} {
		expect(t, name+" staff status", e.js("PUT", statusURL, tok, map[string]string{"status": "Resolved"}), http.StatusForbidden)
	}
	var status string
	e.db.QueryRow(`SELECT status FROM public.complaints WHERE id = $1`, id).Scan(&status)
	if status != "Resolved" {
		t.Errorf("forbidden attempts must not change the status, got %s", status)
	}

	// Staff cannot assign or reassign
	expect(t, "staff reassigns", e.js("PUT", assignURL, staff1, map[string]any{"staff_id": s2}), http.StatusForbidden)

	// Maintenance Admin reassigns; the new staff member takes over, the old one loses access
	r = e.js("PUT", assignURL, maint, map[string]any{"staff_id": s2})
	expect(t, "maintenance reassigns", r, http.StatusOK)
	c = complaintFrom(t, r)
	if c["assigned_to_name"] != "Name test_a_staff2" || c["assigned_by"] != "Name test_a_maint" {
		t.Errorf("unexpected reassignment result: %s", r.body)
	}
	expect(t, "old staff sets status", e.js("PUT", statusURL, staff1, map[string]string{"status": "Resolved"}), http.StatusForbidden)
	expect(t, "new staff sets status", e.js("PUT", statusURL, staff2, map[string]string{"status": "Resolved"}), http.StatusOK)
	e.db.QueryRow(`SELECT status FROM public.complaints WHERE id = $1`, id).Scan(&status)
	if status != "Resolved" {
		t.Errorf("reassigning must keep the status, got %s", status)
	}

	// deleting the staff account keeps the complaint, unassigned
	e.db.Exec(`DELETE FROM public.users WHERE id = $1`, s2)
	r = e.js("GET", "/api/admin/complaints", prov, nil)
	for _, item := range r.json()["complaints"].([]any) {
		if m := item.(map[string]any); m["subject"] == "test_ assign me" && (m["assigned_to"] != nil || m["assigned_to_name"] != "") {
			t.Errorf("complaint should become unassigned when the staff account is deleted: %v", m)
		}
	}
}

func goodComplaintWithSubject(subject string) map[string]string {
	return map[string]string{"category": "Water", "subject": subject, "location": "Room 214", "description": "The tap leaks all night."}
}
