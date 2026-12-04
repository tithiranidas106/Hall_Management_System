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
| GET | `/api/directory` | Any authenticated user | Public-safe directory entries for students, hall authority and staff; student contact details are not exposed |
| GET | `/api/admin/students` | Provost only | Detailed student list for hall-member management; includes contact and room details |
| POST | `/api/admin/people` | Provost only | Creates a personnel account with a permitted non-student role |
| GET | `/api/admin/people` | Provost only | Lists Provost and personnel accounts; never returns password hashes |
| GET | `/api/notices` | Any logged-in user | Newest first. Optional `?q=` (title/body search) and `?category=` filters. Returns `{ "notices": [...], "total": n }` |
| POST | `/api/notices` | Provost, Maintenance Admin | Body `{ "title", "category", "body" }`; the author is taken from the login token |
| PUT | `/api/notices/:id` | Provost, Maintenance Admin | Edits a notice; `404` if it does not exist |
| DELETE | `/api/notices/:id` | Provost, Maintenance Admin | Deletes a notice; `404` if it does not exist |
| POST | `/api/complaints` | Students only | Body `{ "category", "subject", "location" (optional), "description" }`; the owner is taken from the login token; starts as `Pending` |
| GET | `/api/complaints/my` | Students only | The logged-in student's own complaints, newest first. Returns `{ "complaints": [...], "total": n }` |
| GET | `/api/admin/complaints` | Provost, Maintenance Admin | Every complaint, newest first, with the student's name and room |
| GET | `/api/admin/complaint-assignees` | Provost, Maintenance Admin | Registered accounts with the Staff role: `{ "staff": [{ "id", "name" }] }` |
| PUT | `/api/admin/complaints/:id/assign` | Provost, Maintenance Admin | Body `{ "staff_id": n }`. Assigns or reassigns; `400` unless that account exists and has the Staff role; stores `assigned_to`, `assigned_by` (from the token) and `assigned_at`; the status is not changed |
| GET | `/api/staff/complaints/my` | Staff only | Only complaints assigned to the logged-in staff member |
| PUT | `/api/staff/complaints/:id/status` | Staff only (the ONLY way to change a status) | Body `{ "status": "Pending" \| "Open" \| "Resolved" }`, any capitalisation. Only forward, one step at a time: Pending → Open → Resolved. `403` if the complaint is not assigned to you, `400` for a step the workflow does not allow, `404` if it does not exist |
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

## Student profile (added)
| Method | Path | Who | Notes |
|---|---|---|---|
| GET | /api/student/profile | student | own profile only (id comes from the JWT) |
| PUT | /api/student/profile | student | changes name, phone, email only; other fields in the body are ignored |
| PUT | /api/student/change-password | student | current + new + confirm; other devices are logged out, this one gets a fresh token |
| GET / POST / DELETE | /api/student/profile/picture | student | JPEG/PNG up to 2 MB, re-encoded, stored as a random file name in `UPLOAD_DIR` |
| PUT | /api/admin/students/room | provost | body `{registration_number, room_number}` |

`schema.sql` adds `users.profile_picture` and `users.token_version` (safe to run on an existing database).

Integration tests (real PostgreSQL, use an empty TEST database, never your real one):

    TEST_DATABASE_URL="postgres://postgres:PASSWORD@localhost:5432/hallease_test?sslmode=disable" go test ./...

Without `TEST_DATABASE_URL` those tests are skipped and only the unit tests run.


## Phase 5: Community and Notifications

The Community Feed and notification features use PostgreSQL through authenticated APIs.
The current migration is additive and repeatable: it creates the community tables only when
missing, adds notification metadata columns when missing, and does not drop existing tables
or rows.

### Community API

| Method | Path | Access |
|---|---|---|
| GET | `/api/community/posts` | Any authenticated user |
| POST | `/api/community/posts` | Any authenticated user |
| PUT | `/api/community/posts/:id` | Original post author only |
| DELETE | `/api/community/posts/:id` | Original post author only |
| POST | `/api/community/posts/:id/reactions` | Any authenticated user |
| GET | `/api/community/posts/:id/comments` | Any authenticated user |
| POST | `/api/community/posts/:id/comments` | Any authenticated user |
| DELETE | `/api/community/comments/:id` | Original comment author only |
| POST | `/api/community/upload` | Any authenticated user; JPG/PNG/WebP up to 5 MB |

A user may have one reaction per post. Sending the same emoji again removes it; sending
a different emoji changes the existing reaction. Post and comment authors are taken from
the verified JWT context, never from browser-supplied user IDs.

### Notification API

| Method | Path | Access |
|---|---|---|
| GET | `/api/notifications` | Own notifications only |
| GET | `/api/notifications/unread-count` | Own unread count |
| PUT | `/api/notifications/:id/read` | Own notification only |
| PUT | `/api/notifications/read-all` | Own notifications only |

New reactions and comments create a notification for the post owner (not for self-actions).

### Existing database permissions

The application database role must have CRUD permission on the three community tables and
USAGE/SELECT on their sequences. If the current role does not have these privileges, run
`phase5_permissions.sql` as the table owner or a PostgreSQL superuser. This script grants
permissions only; it does not change table ownership or data.

Uploaded community images are stored in `backend/uploads/community` (or the configured
`UPLOAD_DIR`) and served from `/uploads/community/`. Keep the uploads folder in backups.
