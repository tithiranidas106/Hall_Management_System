# HallEase backend (registration + login)

    cd backend
    cp .env.example .env     # then fill in DATABASE_URL and JWT_SECRET
    go run .                 # applies schema.sql, creates demo accounts, listens on :8080

`.env` needs `JWT_SECRET` (at least 32 random characters, e.g. `openssl rand -base64 32`).
The server refuses to start without it.

## API
| Method | Path | Notes |
|---|---|---|
| POST | /api/register | always creates a `student`; any `role` in the request is ignored |
| POST | /api/login | body `{registration_number, password}`, returns `{token, user}` |
| GET | /api/me | `Authorization: Bearer <token>`; role is read from the database |

## Database
`schema.sql` is safe to run again and never deletes data. For a database created earlier it adds
`room_number`, unique indexes on `registration_number` and `lower(email)`, and a role check
(`NOT VALID`, so old rows are not rewritten). If old rows contain duplicates the unique index is
skipped with a WARNING; remove the duplicates by hand and restart the server.

## Demo accounts (local development only)
Created on start when they do not exist. Password: `DEMO_PASSWORD` from `.env`, otherwise `Hall@12345`.

| Login ID | Role | Login tab |
|---|---|---|
| provost01 | provost | Provost |
| admin.dining / admin.payment / admin.maintenance | admin_dining / admin_payment / admin_maintenance | Admin |
| staff01 .. staff04 | staff | Staff |
| security01 | security | Security |

Before real use: set `SEED_DEMO_USERS=false` (or `APP_ENV=production`, which also turns them off),
and change the passwords of accounts that were already created.

## Tests
`go test ./...` runs the registration validation tests.
