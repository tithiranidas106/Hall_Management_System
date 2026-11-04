package main

import (
	"database/sql"
	"log"
	"os"

	"golang.org/x/crypto/bcrypt"
)

type seedUser struct {
	LoginID string
	Name    string
	Phone   string
	Email   string
	Role    string
}

// Only this bootstrap account is created automatically.
// Other personnel accounts must be created by an authenticated Provost.
const defaultProvostPassword = "Hall@12345"

var seedUsers = []seedUser{
	{"provost01", "Dr. Shamima Nasrin", "01811-100001", "provost@hallease.local", RoleProvost},
}

// SeedProvostAccount creates the single default Provost account when it does not exist.
// It never changes an existing account and never creates staff, security, or admin accounts.
//
// SEED_PROVOST=false (or legacy SEED_DEMO_USERS=false) disables seeding.
// In production, seeding is opt-in and requires PROVOST_PASSWORD (or legacy DEMO_PASSWORD).
func SeedProvostAccount(db *sql.DB) {
	flag := os.Getenv("SEED_PROVOST")
	if flag == "" {
		// Keep compatibility with existing local .env files.
		flag = os.Getenv("SEED_DEMO_USERS")
	}
	production := os.Getenv("APP_ENV") == "production"

	if flag == "false" || (production && flag != "true") {
		return
	}

	password := os.Getenv("PROVOST_PASSWORD")
	if password == "" {
		password = os.Getenv("DEMO_PASSWORD") // backwards compatibility
	}
	if password == "" {
		if production {
			log.Println("seed: skipped; set PROVOST_PASSWORD to create the default Provost account")
			return
		}
		password = defaultProvostPassword
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		log.Println("seed: could not hash Provost password:", err)
		return
	}

	u := seedUsers[0]
	res, err := db.Exec(
		`INSERT INTO public.users
		 (name, registration_number, room_number, phone, email, department, session, password_hash, role)
		 SELECT $1::varchar, $2::varchar, '', $3::varchar, $4::varchar, '', '', $5::text, $6::varchar
		 WHERE NOT EXISTS (
		     SELECT 1 FROM public.users
		     WHERE lower(registration_number) = lower($2::varchar)
		        OR lower(email) = lower($4::varchar)
		 )`,
		u.Name, u.LoginID, u.Phone, u.Email, string(hash), RoleProvost,
	)
	if err != nil {
		log.Println("seed: could not create default Provost account:", err)
		return
	}

	if n, _ := res.RowsAffected(); n > 0 {
		log.Println("seed: created the default Provost account (login ID: provost01). Set PROVOST_PASSWORD in backend/.env to choose its password.")
	} else {
		log.Println("seed: default Provost account already exists or its login ID/email is already in use; existing data was left unchanged.")
	}
}
