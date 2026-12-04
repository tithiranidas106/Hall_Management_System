package main

// Notice board tests against real PostgreSQL (skipped unless TEST_DATABASE_URL is set; see
// integration_test.go). Rows created here have titles starting with "test_" and are removed afterwards.

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func noticeID(t *testing.T, r resp) int64 {
	t.Helper()
	n, _ := r.json()["notice"].(map[string]any)
	id, _ := n["id"].(float64)
	if id <= 0 {
		t.Fatalf("response has no notice id: %s", r.body)
	}
	return int64(id)
}

func TestNoticesAPI(t *testing.T) {
	e := newTestEnv(t)
	clean := func() { e.db.Exec(`DELETE FROM public.notices WHERE title LIKE 'test\_%'`) }
	clean()
	t.Cleanup(clean)

	const pw = "Passw0rd!"
	studentID := e.addUser("test_n_stu", RoleStudent, pw, "101")
	provID := e.addUser("test_n_prov", RoleProvost, pw, "")
	e.addUser("test_n_maint", RoleAdminMaintenance, pw, "")
	e.addUser("test_n_dine", RoleAdminDining, pw, "")
	stu, _ := e.login("test_n_stu", pw)
	prov, _ := e.login("test_n_prov", pw)
	maint, _ := e.login("test_n_maint", pw)
	dine, _ := e.login("test_n_dine", pw)

	// 2. no token
	expect(t, "list without token", e.js("GET", "/api/notices", "", nil), http.StatusUnauthorized)

	// 6. Provost publishes; the author comes from the token, not from the body
	r := e.js("POST", "/api/notices", prov, map[string]any{
		"title": "test_ Water off", "category": "Maintenance", "body": "9 AM to 2 PM",
		"created_by": 999999, "role": "student", "created_by_name": "Mallory"})
	expect(t, "provost publish", r, http.StatusCreated)
	first := noticeID(t, r)
	var firstNoticeAlerts int
	if err := e.db.QueryRow(`SELECT COUNT(*) FROM public.notifications WHERE notice_id=$1 AND recipient_user_id=$2`, first, studentID).Scan(&firstNoticeAlerts); err != nil {
		t.Fatal("count student notice notifications:", err)
	}
	if firstNoticeAlerts != 1 {
		t.Errorf("publishing a notice should notify the student exactly once; got %d", firstNoticeAlerts)
	}
	studentNotifications := e.js("GET", "/api/notifications", stu, nil)
	expect(t, "student notification list", studentNotifications, http.StatusOK)
	listed := studentNotifications.json()["notifications"].([]any)
	foundNoticeAlert := false
	for _, raw := range listed {
		item := raw.(map[string]any)
		if item["notice_id"] == float64(first) && strings.Contains(item["message"].(string), "test_ Water off") {
			foundNoticeAlert = true
			break
		}
	}
	if !foundNoticeAlert {
		t.Errorf("student notification list should include the newly published notice: %s", studentNotifications.body)
	}
	n := r.json()["notice"].(map[string]any)
	if int64(n["created_by"].(float64)) != provID || n["created_by_name"] != "Name test_n_prov" {
		t.Errorf("author should come from the token, got %v / %v", n["created_by"], n["created_by_name"])
	}
	if n["edited"] != false {
		t.Errorf("new notice should not be marked edited")
	}

	// 7. Maintenance Admin publishes
	r = e.js("POST", "/api/notices", maint, map[string]string{"title": "test_ Fee 50% extended", "category": "Payment", "body": "until Friday"})
	expect(t, "maintenance publish", r, http.StatusCreated)
	second := noticeID(t, r)
	var secondNoticeAlerts int
	if err := e.db.QueryRow(`SELECT COUNT(*) FROM public.notifications WHERE notice_id=$1 AND recipient_user_id=$2`, second, studentID).Scan(&secondNoticeAlerts); err != nil {
		t.Fatal("count maintenance notice notifications:", err)
	}
	if secondNoticeAlerts != 1 {
		t.Errorf("Maintenance Admin publishing should notify the student exactly once; got %d", secondNoticeAlerts)
	}

	// 3. students and other admins cannot publish / edit / delete
	body := map[string]string{"title": "test_ hack", "category": "General", "body": "x"}
	for name, tok := range map[string]string{"student": stu, "dining admin": dine} {
		expect(t, name+" publish", e.js("POST", "/api/notices", tok, body), http.StatusForbidden)
		expect(t, name+" edit", e.js("PUT", fmt.Sprintf("/api/notices/%d", first), tok, body), http.StatusForbidden)
		expect(t, name+" delete", e.js("DELETE", fmt.Sprintf("/api/notices/%d", first), tok, nil), http.StatusForbidden)
	}

	// 1. any logged-in user reads, newest first, search and filter work
	for name, tok := range map[string]string{"student": stu, "provost": prov} {
		r = e.js("GET", "/api/notices?q=test_", tok, nil)
		expect(t, name+" list", r, http.StatusOK)
	}
	r = e.js("GET", "/api/notices?q=test_", stu, nil)
	list := r.json()["notices"].([]any)
	if len(list) != 2 || int64(list[0].(map[string]any)["id"].(float64)) != second {
		t.Errorf("want 2 notices, newest (id %d) first; got %s", second, r.body)
	}
	if got := len(e.js("GET", "/api/notices?q=50%25", stu, nil).json()["notices"].([]any)); got != 1 {
		t.Errorf("search for '50%%' should find exactly 1 notice, got %d", got)
	}
	if got := len(e.js("GET", "/api/notices?q=9+am", stu, nil).json()["notices"].([]any)); got != 1 {
		t.Errorf("search in the body (case-insensitive) should find 1 notice, got %d", got)
	}
	if got := len(e.js("GET", "/api/notices?q=test_&category=Payment", stu, nil).json()["notices"].([]any)); got != 1 {
		t.Errorf("category filter should find 1 notice, got %d", got)
	}
	r = e.js("GET", "/api/notices?q=no-such-text-anywhere", stu, nil)
	expect(t, "empty search", r, http.StatusOK)
	if got := r.json()["notices"].([]any); len(got) != 0 {
		t.Errorf("empty result must be [], got %v", got)
	}

	// 10-11. validation
	expect(t, "empty title", e.js("POST", "/api/notices", prov, map[string]string{"title": " ", "category": "General", "body": "x"}), http.StatusBadRequest)
	expect(t, "empty body", e.js("POST", "/api/notices", prov, map[string]string{"title": "test_ x", "category": "General", "body": " "}), http.StatusBadRequest)
	expect(t, "bad category", e.js("POST", "/api/notices", prov, map[string]string{"title": "test_ x", "category": "Sports", "body": "x"}), http.StatusBadRequest)

	// 8. edit: content changes, author stays, updated_at moves, flagged as edited
	r = e.js("PUT", fmt.Sprintf("/api/notices/%d", first), maint, map[string]string{"title": "test_ Water back", "category": "General", "body": "restored"})
	expect(t, "maintenance edit", r, http.StatusOK)
	n = r.json()["notice"].(map[string]any)
	if n["title"] != "test_ Water back" || n["category"] != "General" || n["edited"] != true || int64(n["created_by"].(float64)) != provID {
		t.Errorf("unexpected edit result: %s", r.body)
	}

	// 12. nonexistent notice
	expect(t, "edit missing", e.js("PUT", "/api/notices/999999999", prov, body), http.StatusNotFound)
	expect(t, "delete missing", e.js("DELETE", "/api/notices/999999999", prov, nil), http.StatusNotFound)

	// 9. delete, then it is really gone
	expect(t, "provost delete", e.js("DELETE", fmt.Sprintf("/api/notices/%d", first), prov, nil), http.StatusOK)
	expect(t, "maintenance delete", e.js("DELETE", fmt.Sprintf("/api/notices/%d", second), maint, nil), http.StatusOK)
	expect(t, "delete twice", e.js("DELETE", fmt.Sprintf("/api/notices/%d", first), prov, nil), http.StatusNotFound)
	if got := len(e.js("GET", "/api/notices?q=test_", stu, nil).json()["notices"].([]any)); got != 0 {
		t.Errorf("notices should be gone, %d left", got)
	}
}

// Deleting the author's account keeps the notice (created_by becomes NULL).
func TestNoticeSurvivesAuthorDeletion(t *testing.T) {
	e := newTestEnv(t)
	e.db.Exec(`DELETE FROM public.notices WHERE title LIKE 'test\_%'`)
	t.Cleanup(func() { e.db.Exec(`DELETE FROM public.notices WHERE title LIKE 'test\_%'`) })
	const pw = "Passw0rd!"
	uid := e.addUser("test_n_gone", RoleProvost, pw, "")
	e.addUser("test_n_stu2", RoleStudent, pw, "102")
	tok, _ := e.login("test_n_gone", pw)
	stu, _ := e.login("test_n_stu2", pw)
	expect(t, "publish", e.js("POST", "/api/notices", tok, map[string]string{"title": "test_ orphan", "category": "Event", "body": "x"}), http.StatusCreated)
	if _, err := e.db.Exec(`DELETE FROM public.users WHERE id = $1`, uid); err != nil {
		t.Fatal(err)
	}
	r := e.js("GET", "/api/notices?q=test_+orphan", stu, nil)
	expect(t, "list", r, http.StatusOK)
	list := r.json()["notices"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["created_by"] != nil {
		t.Errorf("notice should survive with created_by null: %s", r.body)
	}
}
