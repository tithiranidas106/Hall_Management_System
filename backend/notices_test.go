package main

// Unit tests for the notice board that need NO database: validation, route authorization and
// database-failure handling (the DB below points at a port where nothing listens).
// Tests that need real PostgreSQL are in notices_integration_test.go.

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// unreachableDB never connects: every query fails quickly with "connection refused".
func unreachableDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("pgx", "postgres://nobody:nopass@127.0.0.1:1/none?sslmode=disable&connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// noticeRouterAs mounts the real notice routes behind a stub that plays AuthRequired for the given role.
func noticeRouterAs(t *testing.T, role string) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	secured := r.Group("/api", func(c *gin.Context) {
		c.Set("user_id", int64(7))
		c.Set("role", role)
		c.Next()
	})
	registerNoticeRoutes(secured, &NoticeHandler{DB: unreachableDB(t)})
	return r
}

func callJSON(h http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if body != nil {
		json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

var goodNotice = map[string]string{"title": "Water off", "category": "Maintenance", "body": "9 AM to 2 PM"}

func TestNoticeValidation(t *testing.T) {
	cases := []struct {
		name string
		req  NoticeRequest
		want string
	}{
		{"valid", NoticeRequest{"T", "General", "B"}, ""},
		{"empty title", NoticeRequest{"", "General", "B"}, "Title is required"},
		{"whitespace title", NoticeRequest{"   \t", "General", "B"}, "Title is required"},
		{"empty body", NoticeRequest{"T", "General", ""}, "Details are required"},
		{"whitespace body", NoticeRequest{"T", "General", " \n "}, "Details are required"},
		{"empty category", NoticeRequest{"T", "", "B"}, "Category is required"},
		{"unknown category", NoticeRequest{"T", "Sports", "B"}, "valid category"},
		{"wrong-case category", NoticeRequest{"T", "general", "B"}, "valid category"},
		{"long title", NoticeRequest{strings.Repeat("x", 201), "General", "B"}, "at most 200"},
		{"long body", NoticeRequest{"T", "General", strings.Repeat("x", 5001)}, "at most 5000"},
	}
	for _, tc := range cases {
		req := tc.req
		cleanNoticeRequest(&req)
		got := validateNoticeRequest(req)
		if tc.want == "" && got != "" || tc.want != "" && !strings.Contains(got, tc.want) {
			t.Errorf("%s: got %q, want containing %q", tc.name, got, tc.want)
		}
	}
	for _, c := range []string{"General", "Payment", "Maintenance", "Event", "Dining"} {
		if !isNoticeCategory(c) {
			t.Errorf("%s should be allowed", c)
		}
	}
}

func TestLikePatternEscapesWildcards(t *testing.T) {
	if got := likePattern(`50%_off\`); got != `%50\%\_off\\%` {
		t.Errorf("likePattern = %q", got)
	}
}

// 2. unauthenticated users cannot use any notice endpoint (real router, real AuthRequired)
func TestNoticesRequireLogin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := newRouter(unreachableDB(t), t.TempDir())
	for _, ep := range []struct{ method, path string }{
		{"GET", "/api/notices"}, {"POST", "/api/notices"}, {"PUT", "/api/notices/1"}, {"DELETE", "/api/notices/1"},
	} {
		w := callJSON(router, ep.method, ep.path, goodNotice)
		if w.Code != http.StatusUnauthorized {
			t.Errorf("%s %s without a token: got %d, want 401", ep.method, ep.path, w.Code)
		}
	}
}

// 3-5. students (and the other admin kinds) can read but never write
func TestNonManagersCannotWriteNotices(t *testing.T) {
	for _, role := range []string{RoleStudent, RoleAdminDining, RoleAdminPayment, RoleStaff, RoleSecurity} {
		r := noticeRouterAs(t, role)
		for _, ep := range []struct{ method, path string }{
			{"POST", "/api/notices"}, {"PUT", "/api/notices/1"}, {"DELETE", "/api/notices/1"},
		} {
			if w := callJSON(r, ep.method, ep.path, goodNotice); w.Code != http.StatusForbidden {
				t.Errorf("%s %s %s: got %d, want 403", role, ep.method, ep.path, w.Code)
			}
		}
		// reading passes authorization (the dead database then gives 500, not 403)
		if w := callJSON(r, "GET", "/api/notices", nil); w.Code == http.StatusForbidden || w.Code == http.StatusUnauthorized {
			t.Errorf("%s GET: got %d, reading must be allowed", role, w.Code)
		}
	}
}

// 6-7, 10-12. Provost and Maintenance Admin pass authorization; bad input is rejected with 400
// BEFORE the database is touched (the database here is unreachable).
func TestManagersGetValidationErrors(t *testing.T) {
	bad := []map[string]string{
		{"title": "", "category": "General", "body": "x"},
		{"title": "   ", "category": "General", "body": "x"},
		{"title": "x", "category": "General", "body": " "},
		{"title": "x", "category": "Nonsense", "body": "x"},
		{"title": "x", "category": "", "body": "x"},
	}
	for _, role := range []string{RoleProvost, RoleAdminMaintenance} {
		r := noticeRouterAs(t, role)
		for i, body := range bad {
			if w := callJSON(r, "POST", "/api/notices", body); w.Code != http.StatusBadRequest {
				t.Errorf("%s POST bad[%d]: got %d, want 400", role, i, w.Code)
			}
			if w := callJSON(r, "PUT", "/api/notices/1", body); w.Code != http.StatusBadRequest {
				t.Errorf("%s PUT bad[%d]: got %d, want 400", role, i, w.Code)
			}
		}
		if w := callJSON(r, "POST", "/api/notices", nil); w.Code != http.StatusBadRequest {
			t.Errorf("%s POST empty body: got %d, want 400", role, w.Code)
		}
		for _, id := range []string{"abc", "0", "-3", "1.5"} {
			if w := callJSON(r, "PUT", "/api/notices/"+id, goodNotice); w.Code != http.StatusBadRequest {
				t.Errorf("%s PUT id %q: got %d, want 400", role, id, w.Code)
			}
			if w := callJSON(r, "DELETE", "/api/notices/"+id, nil); w.Code != http.StatusBadRequest {
				t.Errorf("%s DELETE id %q: got %d, want 400", role, id, w.Code)
			}
		}
		if w := callJSON(r, "GET", "/api/notices?category=Sports", nil); w.Code != http.StatusBadRequest {
			t.Errorf("%s GET invalid category: got %d, want 400", role, w.Code)
		}
	}
}

// 13. a failing database gives a clean 500 JSON error, never a crash or a leaked driver message.
func TestNoticeDatabaseErrors(t *testing.T) {
	r := noticeRouterAs(t, RoleProvost)
	for _, ep := range []struct {
		method, path string
		body         any
	}{
		{"GET", "/api/notices", nil},
		{"POST", "/api/notices", goodNotice},
		{"PUT", "/api/notices/1", goodNotice},
		{"DELETE", "/api/notices/1", nil},
	} {
		w := callJSON(r, ep.method, ep.path, ep.body)
		if w.Code != http.StatusInternalServerError {
			t.Errorf("%s %s with DB down: got %d, want 500", ep.method, ep.path, w.Code)
			continue
		}
		if strings.Contains(strings.ToLower(w.Body.String()), "refused") || strings.Contains(w.Body.String(), "127.0.0.1") {
			t.Errorf("%s %s leaks a database error: %s", ep.method, ep.path, w.Body.String())
		}
	}
}
