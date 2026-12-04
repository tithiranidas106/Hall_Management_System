package main

// Integration tests: real router + real PostgreSQL. They are skipped unless
// TEST_DATABASE_URL is set, e.g.
//   TEST_DATABASE_URL="postgres://postgres:pw@localhost:5432/hallease_test?sslmode=disable" go test ./...
// Use a separate empty test database; the tests only create/delete rows named test_*.

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

type testEnv struct {
	t      *testing.T
	db     *sql.DB
	router http.Handler
	dir    string
}

func newTestEnv(t *testing.T) *testEnv {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	t.Setenv("JWT_SECRET", "test-secret-test-secret-test-secret-123456")
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(schemaSQL); err != nil {
		t.Fatal("schema: ", err)
	}
	db.Exec(`DELETE FROM public.users WHERE registration_number ~ '^test[_-]'`)
	t.Cleanup(func() { db.Exec(`DELETE FROM public.users WHERE registration_number ~ '^test[_-]'`) })
	dir := t.TempDir()
	return &testEnv{t: t, db: db, router: newRouter(db, dir), dir: dir}
}

func (e *testEnv) addUser(login, role, password, room string) int64 {
	hash, _ := bcrypt.GenerateFromPassword([]byte(password), 4)
	var id int64
	err := e.db.QueryRow(`INSERT INTO public.users (name, registration_number, room_number, phone, email, department, session, password_hash, role)
		VALUES ($1,$2,$3,'01711111111',$4,'Physics','2021-22',$5,$6) RETURNING id`,
		"Name "+login, login, room, login+"@t.example", string(hash), role).Scan(&id)
	if err != nil {
		e.t.Fatal(err)
	}
	return id
}

type resp struct {
	code int
	body []byte
	hdr  http.Header
}

func (r resp) json() map[string]any {
	var m map[string]any
	json.Unmarshal(r.body, &m)
	return m
}

func (e *testEnv) do(method, path, token, ctype string, body []byte) resp {
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	b, _ := io.ReadAll(w.Body)
	return resp{w.Code, b, w.Header()}
}

func (e *testEnv) js(method, path, token string, v any) resp {
	b, _ := json.Marshal(v)
	return e.do(method, path, token, "application/json", b)
}

func (e *testEnv) login(id, pw string) (string, resp) {
	r := e.js("POST", "/api/login", "", map[string]string{"registration_number": id, "password": pw})
	tok, _ := r.json()["token"].(string)
	return tok, r
}

func (e *testEnv) upload(token string, filename string, data []byte) resp {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", `form-data; name="picture"; filename="`+filename+`"`)
	h.Set("Content-Type", "image/jpeg")
	part, _ := mw.CreatePart(h)
	part.Write(data)
	mw.Close()
	return e.do("POST", "/api/student/profile/picture", token, mw.FormDataContentType(), buf.Bytes())
}

func (e *testEnv) files() []string {
	m, _ := filepath.Glob(filepath.Join(e.dir, "*"))
	return m
}

func (e *testEnv) col(id int64, col string) string {
	var v sql.NullString
	e.db.QueryRow(`SELECT `+col+`::text FROM public.users WHERE id=$1`, id).Scan(&v)
	return v.String
}

func expect(t *testing.T, name string, r resp, code int) {
	t.Helper()
	if r.code != code {
		t.Errorf("%s: got %d, want %d (%s)", name, r.code, code, strings.TrimSpace(string(r.body)))
	}
}

func TestProfileAPI(t *testing.T) {
	e := newTestEnv(t)
	const pw = "Passw0rd!"
	aID := e.addUser("test_a", RoleStudent, pw, "214")
	bID := e.addUser("test_b", RoleStudent, pw, "305")
	e.addUser("test_prov", RoleProvost, pw, "")
	e.addUser("test_staff", RoleStaff, pw, "")
	aTok, _ := e.login("test_a", pw)
	bTok, _ := e.login("test_b", pw)
	pTok, _ := e.login("test_prov", pw)
	sTok, _ := e.login("test_staff", pw)
	if aTok == "" || bTok == "" || pTok == "" || sTok == "" {
		t.Fatal("login failed for test accounts")
	}

	t.Run("get profile returns own data and no secrets", func(t *testing.T) {
		r := e.do("GET", "/api/student/profile", aTok, "", nil)
		expect(t, "get", r, 200)
		p := r.json()["profile"].(map[string]any)
		if p["registration_number"] != "test_a" || p["room_number"] != "214" || p["department"] != "Physics" || p["has_picture"] != false {
			t.Errorf("unexpected profile %v", p)
		}
		low := strings.ToLower(string(r.body))
		for _, bad := range []string{"password", "hash", "token_version", "$2a$"} {
			if strings.Contains(low, bad) {
				t.Errorf("response leaks %q", bad)
			}
		}
	})

	t.Run("authentication and roles", func(t *testing.T) {
		expect(t, "no token", e.do("GET", "/api/student/profile", "", "", nil), 401)
		expect(t, "garbage token", e.do("GET", "/api/student/profile", "abc.def.ghi", "", nil), 401)
		expect(t, "provost", e.do("GET", "/api/student/profile", pTok, "", nil), 403)
		expect(t, "staff", e.do("GET", "/api/student/profile", sTok, "", nil), 403)
		expect(t, "provost put", e.js("PUT", "/api/student/profile", pTok, map[string]string{"name": "x"}), 403)
		expect(t, "staff password", e.js("PUT", "/api/student/change-password", sTok, map[string]string{}), 403)
		expect(t, "provost picture", e.do("GET", "/api/student/profile/picture", pTok, "", nil), 403)
		expect(t, "no token put", e.js("PUT", "/api/student/profile", "", map[string]string{"name": "x"}), 401)
		// expired and alg=none tokens
		sec := []byte("test-secret-test-secret-test-secret-123456")
		old, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"user_id": aID, "role": "student", "exp": time.Now().Add(-time.Minute).Unix()}).SignedString(sec)
		expect(t, "expired", e.do("GET", "/api/student/profile", old, "", nil), 401)
		none, _ := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.MapClaims{"user_id": aID, "role": "student", "exp": time.Now().Add(time.Hour).Unix()}).SignedString(jwt.UnsafeAllowNoneSignatureType)
		expect(t, "alg none", e.do("GET", "/api/student/profile", none, "", nil), 401)
		wrong, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"user_id": aID, "role": "student", "exp": time.Now().Add(time.Hour).Unix()}).SignedString([]byte("another-secret-another-secret-123456"))
		expect(t, "wrong signature", e.do("GET", "/api/student/profile", wrong, "", nil), 401)
		// a token with no "tv" claim (issued before this feature) still works for version 0
		legacy, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"user_id": aID, "role": "student", "exp": time.Now().Add(time.Hour).Unix()}).SignedString(sec)
		expect(t, "legacy token", e.do("GET", "/api/me", legacy, "", nil), 200)
		// a forged role claim does not help: the role comes from the database
		forged, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"user_id": aID, "role": "provost", "exp": time.Now().Add(time.Hour).Unix()}).SignedString(sec)
		expect(t, "forged role on admin route", e.do("GET", "/api/admin/people", forged, "", nil), 403)
	})

	t.Run("update permitted fields only", func(t *testing.T) {
		r := e.js("PUT", "/api/student/profile", aTok, map[string]any{
			"name": "  Rina New ", "phone": "01812 345678", "email": "Rina.New@T.example",
			"registration_number": "hacked", "department": "Hacking", "session": "1999", "room_number": "999", "role": "provost", "id": bID,
		})
		expect(t, "update", r, 200)
		p := r.json()["profile"].(map[string]any)
		if p["name"] != "Rina New" || p["phone"] != "01812345678" || p["email"] != "rina.new@t.example" {
			t.Errorf("not saved/cleaned: %v", p)
		}
		if e.col(aID, "registration_number") != "test_a" || e.col(aID, "department") != "Physics" ||
			e.col(aID, "session") != "2021-22" || e.col(aID, "room_number") != "214" || e.col(aID, "role") != "student" {
			t.Error("forbidden fields were changed")
		}
		if e.col(bID, "name") != "Name test_b" || e.col(bID, "email") != "test_b@t.example" {
			t.Error("another student was modified (IDOR)")
		}
		// persisted: a fresh GET shows the new values
		g := e.do("GET", "/api/student/profile", aTok, "", nil).json()["profile"].(map[string]any)
		if g["name"] != "Rina New" {
			t.Error("not persisted in PostgreSQL")
		}
	})

	t.Run("update validation and duplicates", func(t *testing.T) {
		expect(t, "empty name", e.js("PUT", "/api/student/profile", aTok, map[string]string{"name": " ", "phone": "01712345678", "email": "a@b.co"}), 400)
		expect(t, "bad phone", e.js("PUT", "/api/student/profile", aTok, map[string]string{"name": "A", "phone": "12ab", "email": "a@b.co"}), 400)
		expect(t, "bad email", e.js("PUT", "/api/student/profile", aTok, map[string]string{"name": "A", "phone": "01712345678", "email": "nope"}), 400)
		expect(t, "bad json", e.do("PUT", "/api/student/profile", aTok, "application/json", []byte("{")), 400)
		r := e.js("PUT", "/api/student/profile", aTok, map[string]string{"name": "A", "phone": "01712345678", "email": "TEST_B@t.example"})
		expect(t, "duplicate email", r, 409)
		r = e.js("PUT", "/api/student/profile", aTok, map[string]string{"name": "A", "phone": "01712345678", "email": "rina.new@t.example"})
		expect(t, "own email again", r, 200)
	})

	t.Run("sql injection strings are stored as text", func(t *testing.T) {
		evil := "x'); DROP TABLE users;--"
		r := e.js("PUT", "/api/student/profile", aTok, map[string]string{"name": evil, "phone": "01712345678", "email": "a1@t.example"})
		expect(t, "evil name", r, 200)
		if e.col(aID, "name") != evil {
			t.Error("name not stored literally")
		}
		var n int
		if err := e.db.QueryRow(`SELECT count(*) FROM public.users`).Scan(&n); err != nil || n == 0 {
			t.Error("users table damaged")
		}
		expect(t, "login with injection", e.js("POST", "/api/login", "", map[string]string{"registration_number": "' OR '1'='1", "password": "x"}), 401)
	})

	t.Run("profile picture", func(t *testing.T) {
		expect(t, "none yet", e.do("GET", "/api/student/profile/picture", aTok, "", nil), 404)
		img := jpegBytes(t, 120, 90)
		r := e.upload(aTok, "me.jpg", img)
		expect(t, "upload jpeg", r, 200)
		name := e.col(aID, "profile_picture")
		if !pictureNameRe.MatchString(name) || strings.Contains(name, "me") {
			t.Fatalf("bad stored name %q", name)
		}
		if len(e.files()) != 1 {
			t.Fatalf("expected 1 file, got %v", e.files())
		}
		g := e.do("GET", "/api/student/profile/picture", aTok, "", nil)
		expect(t, "download", g, 200)
		if g.hdr.Get("Content-Type") != "image/jpeg" || g.hdr.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("bad headers %v", g.hdr)
		}
		if p := e.do("GET", "/api/student/profile", aTok, "", nil).json()["profile"].(map[string]any); p["has_picture"] != true {
			t.Error("has_picture not true")
		}
		// other students and anonymous users cannot get it
		expect(t, "other student has none", e.do("GET", "/api/student/profile/picture", bTok, "", nil), 404)
		expect(t, "anonymous", e.do("GET", "/api/student/profile/picture", "", "", nil), 401)
		// replace with PNG: the old file is deleted
		expect(t, "upload png", e.upload(aTok, "x.png", pngBytes(t, 50, 50)), 200)
		if len(e.files()) != 1 || !strings.HasSuffix(e.col(aID, "profile_picture"), ".png") {
			t.Errorf("old file not replaced: %v", e.files())
		}
		// rejected uploads change nothing
		before := e.col(aID, "profile_picture")
		expect(t, "text as jpg", e.upload(aTok, "evil.jpg", []byte("<?php evil(); ?>")), 400)
		expect(t, "svg", e.upload(aTok, "a.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`)), 400)
		expect(t, "gif", e.upload(aTok, "a.gif", []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;")), 400)
		expect(t, "empty", e.upload(aTok, "a.jpg", nil), 400)
		expect(t, "too big", e.upload(aTok, "big.jpg", append(jpegBytes(t, 40, 40), bytes.Repeat([]byte{1}, 2<<20)...)), 413)
		expect(t, "way too big", e.upload(aTok, "big.jpg", bytes.Repeat([]byte{1}, 5<<20)), 413)
		expect(t, "wrong field", e.do("POST", "/api/student/profile/picture", aTok, "application/json", []byte("{}")), 400)
		expect(t, "not student", e.upload(pTok, "a.jpg", img), 403)
		if e.col(aID, "profile_picture") != before || len(e.files()) != 1 {
			t.Error("a rejected upload changed state")
		}
		// two students keep separate pictures
		expect(t, "b upload", e.upload(bTok, "b.jpg", img), 200)
		if e.col(aID, "profile_picture") == e.col(bID, "profile_picture") || len(e.files()) != 2 {
			t.Error("pictures mixed up")
		}
		// remove
		expect(t, "remove", e.do("DELETE", "/api/student/profile/picture", aTok, "", nil), 200)
		expect(t, "gone", e.do("GET", "/api/student/profile/picture", aTok, "", nil), 404)
		if e.col(aID, "profile_picture") != "" || len(e.files()) != 1 {
			t.Errorf("remove did not clean up: %v", e.files())
		}
		expect(t, "remove again", e.do("DELETE", "/api/student/profile/picture", aTok, "", nil), 200)
		expect(t, "b still has it", e.do("GET", "/api/student/profile/picture", bTok, "", nil), 200)
		expect(t, "remove as staff", e.do("DELETE", "/api/student/profile/picture", sTok, "", nil), 403)
	})

	t.Run("room is managed by the provost", func(t *testing.T) {
		expect(t, "student cannot", e.js("PUT", "/api/admin/students/room", aTok, map[string]string{"registration_number": "test_a", "room_number": "1"}), 403)
		expect(t, "staff cannot", e.js("PUT", "/api/admin/students/room", sTok, map[string]string{"registration_number": "test_a", "room_number": "1"}), 403)
		expect(t, "anonymous", e.js("PUT", "/api/admin/students/room", "", map[string]string{"registration_number": "test_a", "room_number": "1"}), 401)
		expect(t, "provost ok", e.js("PUT", "/api/admin/students/room", pTok, map[string]string{"registration_number": "TEST_A", "room_number": "B-12"}), 200)
		if g := e.do("GET", "/api/student/profile", aTok, "", nil).json()["profile"].(map[string]any); g["room_number"] != "B-12" {
			t.Error("student does not see assigned room")
		}
		expect(t, "unknown student", e.js("PUT", "/api/admin/students/room", pTok, map[string]string{"registration_number": "nobody", "room_number": "1"}), 404)
		expect(t, "not a student", e.js("PUT", "/api/admin/students/room", pTok, map[string]string{"registration_number": "test_staff", "room_number": "1"}), 404)
		expect(t, "bad room", e.js("PUT", "/api/admin/students/room", pTok, map[string]string{"registration_number": "test_a", "room_number": "<b>"}), 400)
	})

	t.Run("cors preflight allows PUT and DELETE", func(t *testing.T) {
		req := httptest.NewRequest("OPTIONS", "/api/student/profile", nil)
		w := httptest.NewRecorder()
		e.router.ServeHTTP(w, req)
		m := w.Header().Get("Access-Control-Allow-Methods")
		if w.Code != 204 || !strings.Contains(m, "PUT") || !strings.Contains(m, "DELETE") {
			t.Errorf("preflight %d %q", w.Code, m)
		}
	})

	t.Run("change password", func(t *testing.T) {
		const np = "Brand-New-9"
		oldHash := e.col(aID, "password_hash")
		bHash := e.col(bID, "password_hash")
		pc := func(cur, n, c string) resp {
			return e.js("PUT", "/api/student/change-password", aTok, map[string]string{"current_password": cur, "new_password": n, "confirm_password": c})
		}
		expect(t, "missing", pc("", np, np), 400)
		expect(t, "short", pc(pw, "abc1234", "abc1234"), 400)
		expect(t, "mismatch", pc(pw, np, np+"x"), 400)
		expect(t, "same as old", pc(pw, pw, pw), 400)
		expect(t, "no token", e.js("PUT", "/api/student/change-password", "", map[string]string{}), 401)
		if r := pc("wrong-password", np, np); r.code != 400 || !strings.Contains(string(r.body), "incorrect") {
			t.Errorf("wrong current: %d %s", r.code, r.body)
		}
		if e.col(aID, "password_hash") != oldHash {
			t.Fatal("password changed despite failures")
		}
		// a second device, logged in before the change
		otherDevice, _ := e.login("test_a", pw)

		r := pc(pw, np, np)
		expect(t, "change", r, 200)
		newTok, _ := r.json()["token"].(string)
		if newTok == "" {
			t.Fatal("no fresh token returned")
		}
		low := strings.ToLower(string(r.body))
		if strings.Contains(low, "hash") || strings.Contains(string(r.body), np) || strings.Contains(string(r.body), "$2a$") {
			t.Error("response leaks secrets")
		}
		nh := e.col(aID, "password_hash")
		if nh == oldHash || !strings.HasPrefix(nh, "$2") || bcrypt.CompareHashAndPassword([]byte(nh), []byte(np)) != nil {
			t.Error("new password is not stored as a bcrypt hash")
		}
		if e.col(bID, "password_hash") != bHash {
			t.Error("another student's password changed")
		}
		// session handling
		expect(t, "old token dead", e.do("GET", "/api/me", aTok, "", nil), 401)
		expect(t, "other device dead", e.do("GET", "/api/student/profile", otherDevice, "", nil), 401)
		expect(t, "new token works", e.do("GET", "/api/me", newTok, "", nil), 200)
		expect(t, "b unaffected", e.do("GET", "/api/me", bTok, "", nil), 200)
		// login
		if _, l := e.login("test_a", pw); l.code != 401 {
			t.Errorf("old password still works: %d", l.code)
		}
		if tok, l := e.login("test_a", np); l.code != 200 || tok == "" {
			t.Errorf("new password does not work: %d", l.code)
		}
		// the new token is also accepted by the profile endpoints
		expect(t, "profile with new token", e.do("GET", "/api/student/profile", newTok, "", nil), 200)
	})

	t.Run("wrong current password is rate limited", func(t *testing.T) {
		tok, _ := e.login("test_b", pw)
		var last resp
		for i := 0; i < 6; i++ {
			last = e.js("PUT", "/api/student/change-password", tok, map[string]string{"current_password": "nope-nope", "new_password": "Another-1234", "confirm_password": "Another-1234"})
		}
		expect(t, "6th wrong attempt", last, 429)
		// even the right password is refused while blocked
		expect(t, "blocked", e.js("PUT", "/api/student/change-password", tok, map[string]string{"current_password": pw, "new_password": "Another-1234", "confirm_password": "Another-1234"}), 429)
	})

	t.Run("regression: register, login, me, personnel", func(t *testing.T) {
		reg := map[string]string{"name": "Reg Test", "registration_number": "test-reg1", "room_number": "12", "phone": "01712345678",
			"email": "test-reg1@t.example", "department": "Physics", "session": "2022-23", "password": "Passw0rd!", "confirm_password": "Passw0rd!", "role": "provost"}
		expect(t, "register", e.js("POST", "/api/register", "", reg), 201)
		var role string
		e.db.QueryRow(`SELECT role FROM public.users WHERE registration_number='test-reg1'`).Scan(&role)
		if role != "student" {
			t.Errorf("registration created role %q", role)
		}
		expect(t, "duplicate", e.js("POST", "/api/register", "", reg), 409)
		tok, l := e.login("test-reg1", "Passw0rd!")
		expect(t, "login", l, 200)
		expect(t, "me", e.do("GET", "/api/me", tok, "", nil), 200)
		expect(t, "bad login", e.js("POST", "/api/login", "", map[string]string{"registration_number": "test-reg1", "password": "bad"}), 401)
		expect(t, "people list as provost", e.do("GET", "/api/admin/people", pTok, "", nil), 200)
		expect(t, "people list as student", e.do("GET", "/api/admin/people", tok, "", nil), 403)
		expect(t, "create personnel as student", e.js("POST", "/api/admin/people", tok, map[string]string{"name": "x"}), 403)
		pr := e.js("POST", "/api/admin/people", pTok, map[string]string{"name": "Test Dining", "registration_number": "test_dine1", "phone": "01712345678",
			"email": "test_dine1@t.example", "role": "admin_dining", "password": "Passw0rd!", "confirm_password": "Passw0rd!"})
		expect(t, "provost creates personnel", pr, 201)
		dTok, dl := e.login("test_dine1", "Passw0rd!")
		expect(t, "new personnel login", dl, 200)
		expect(t, "dining admin cannot use student profile", e.do("GET", "/api/student/profile", dTok, "", nil), 403)
		expect(t, "dining admin cannot list people", e.do("GET", "/api/admin/people", dTok, "", nil), 403)
	})
}
