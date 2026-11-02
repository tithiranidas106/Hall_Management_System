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

// Default password for LOCAL DEVELOPMENT demo accounts only.
// Override it with DEMO_PASSWORD in .env. It is never used when APP_ENV=production.
const defaultDemoPassword = "Hall@12345"

// Accounts that cannot self-register (students register on register.html).
var seedUsers = []seedUser{
	{"provost01", "Dr. Shamima Nasrin", "01811-100001", "provost@hallease.local", RoleProvost},
	{"admin.dining", "Dining Admin", "01811-100002", "admin.dining@hallease.local", RoleAdminDining},
	{"admin.payment", "Payment Admin", "01811-100003", "admin.payment@hallease.local", RoleAdminPayment},
	{"admin.maintenance", "Maintenance Admin", "01811-100004", "admin.maintenance@hallease.local", RoleAdminMaintenance},
	{"staff01", "Abdul Karim", "01811-222001", "karim@hallease.local", RoleStaff},
	{"staff02", "Jamal Mia", "01811-222002", "jamal@hallease.local", RoleStaff},
	{"staff03", "Salma Khatun", "01811-222003", "salma@hallease.local", RoleStaff},
	{"staff04", "Rahim Sheikh", "01811-222004", "rahim@hallease.local", RoleStaff},
	{"security01", "Md. Jalal Uddin", "01811-000013", "jalal@hallease.local", RoleSecurity},
}

// SeedDemoUsers creates the accounts above when they do not exist yet. It never changes
// or overwrites an existing account.
//
//	SEED_DEMO_USERS=false  -> do nothing
//	APP_ENV=production     -> do nothing unless SEED_DEMO_USERS=true AND DEMO_PASSWORD is set
func SeedDemoUsers(db *sql.DB) {
	flag := os.Getenv("SEED_DEMO_USERS")
	production := os.Getenv("APP_ENV") == "production"
	password := os.Getenv("DEMO_PASSWORD")

	if flag == "false" || (production && flag != "true") {
		return
	}
	if password == "" {
		if production {
			log.Println("seed: skipped, set DEMO_PASSWORD to create accounts in production")
			return
		}
		password = defaultDemoPassword
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		log.Println("seed: could not hash password:", err)
		return
	}

	created := 0
	for _, u := range seedUsers {
		// WHERE NOT EXISTS (instead of ON CONFLICT) also works on databases created
		// before the unique constraints were added.
		res, err := db.Exec(
			`INSERT INTO public.users
			 (name, registration_number, room_number, phone, email, department, session, password_hash, role)
			 SELECT $1::varchar, $2::varchar, '', $3::varchar, $4::varchar, '', '', $5::text, $6::varchar
			 WHERE NOT EXISTS (
			     SELECT 1 FROM public.users WHERE registration_number = $2::varchar OR lower(email) = lower($4::varchar)
			 )`,
			u.Name, u.LoginID, u.Phone, u.Email, string(hash), u.Role)
		if err != nil {
			log.Println("seed: could not create", u.LoginID, "->", err)
			continue
		}
		if n, _ := res.RowsAffected(); n > 0 {
			created++
		}
	}

	if created > 0 {
		log.Printf("Demo accounts created: %d (password: DEMO_PASSWORD from .env, otherwise the default in README.md). Change it before real use.", created)
	} else {
		log.Println("Demo accounts already exist.")
	}
}
