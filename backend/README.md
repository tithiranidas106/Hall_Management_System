# HallEase backend

Go/Gin backend for the existing HallEase frontend, using PostgreSQL.

## Run locally

```bash
cd backend
cp .env.example .env
```

Edit `backend/.env` and set:

- `DATABASE_URL` to your local PostgreSQL connection.
- `JWT_SECRET` to a random value of at least 32 characters (`openssl rand -base64 32`).
- `PROVOST_PASSWORD` to a strong password for the default Provost account.

Then run:

```bash
go run .
```

The server applies `schema.sql` safely at startup, connects to PostgreSQL, bootstraps only the default Provost account, and listens on port `8080` (or `PORT` if configured).

Default local Provost login:

- Login ID: `provost01`
- Password: `PROVOST_PASSWORD` from `.env`; if not set in local development, the fallback is `Hall@12345`.

Change the default password before using the system beyond local development.

## Account creation and roles

Only one account is automatically seeded: the default Provost (`provost01`).

Staff, Security Guard, Dining Admin, Payment Admin, and Maintenance Admin accounts are **not** automatically seeded. The authenticated Provost creates them from **Manage Hall Members** in the Provost dashboard.

Previously created accounts in an existing database are not deleted by this code. This is intentional: startup migrations and seeding never delete existing user data.

Public student registration remains available at `POST /api/register`. The server always stores the `student` role; any role value sent by a browser is ignored.

## API

| Method | Path | Access | Notes |
|---|---|---|---|
| POST | `/api/register` | Public | Creates a Student only; request cannot assign a role |
| POST | `/api/login` | Public | Body `{ "registration_number": "...", "password": "..." }`; returns `{ "token", "user" }` |
| GET | `/api/me` | Authenticated | Returns the current account and role from the database |
| POST | `/api/admin/people` | Provost only | Creates a personnel account with a permitted non-student role |
| GET | `/api/admin/people` | Provost only | Lists Provost and personnel accounts; never returns password hashes |
| GET | `/api/health` | Public | Backend health |
| GET | `/api/health/db` | Public | Database health |

### Create personnel request

Send a Bearer JWT belonging to a current Provost:

```json
{
  "name": "Abdul Karim",
  "registration_number": "staff01",
  "phone": "01811-222001",
  "email": "karim@example.com",
  "role": "staff",
  "password": "choose-a-strong-password",
  "confirm_password": "choose-a-strong-password"
}
```

Allowed roles:

- `staff`
- `security`
- `admin_dining`
- `admin_payment`
- `admin_maintenance`

The endpoint rejects `student`, `provost`, unknown roles, invalid fields, duplicate login IDs, and duplicate e-mail addresses. Passwords are stored using bcrypt.

## Database

`schema.sql` is safe to run repeatedly and does not drop or recreate tables or delete rows. It creates `public.users` if needed and applies additive/constraint/index migrations. The unique case-insensitive registration-number index is added when existing data permits it. If legacy case-variant duplicates exist, PostgreSQL logs a warning; existing rows are not removed.

## Existing databases

Changing the seed code does not delete personnel accounts that were seeded by an older version. If those accounts already exist in your database, they remain there to protect existing data. The new code simply stops creating additional demo staff/admin/security accounts on startup.

## Tests

Run:

```bash
go test ./...
```

The tests cover student registration's fixed Student role, the single-Provost seed definition, personnel-role validation, and the Provost-only account creation/listing route authorization.
