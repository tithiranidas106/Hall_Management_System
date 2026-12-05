
## Late Entry (Security Gate)

Late-entry records are now PostgreSQL-backed. The application applies the additive
`late_entry_records` migration from `backend/schema.sql` at startup; existing tables
and application data are not dropped.

- Security: `GET /api/security/students?q=...` searches real student accounts;
  `POST /api/security/late-entries` records a student's entry. The server supplies
  the authoritative Bangladesh-local date/time and the logged-in guard identity.
- Security log/dashboard: `GET /api/security/late-entries` returns records plus
  `total_count`, `today_count`, and `month_count`; optional `date=YYYY-MM-DD` filters
  the returned rows while the summary counts remain global.
- Provost: `GET /api/admin/late-entries` provides the hall-wide records and counts.
- Student: `GET /api/late-entries/my` returns only the authenticated student's
  records and their total/month/today counts.
- A student receives a notification when Security records a late entry. If the
  notification insert fails, the gate record remains saved and the failure is logged.

All late-entry routes are protected by the current database-backed role middleware:
Security can create and view gate records, Provost can view all records, and a Student
can view only their own history. The browser no longer reads or writes the old
`hallease_late` localStorage demo data for these pages.


## Payment Module

See `PAYMENT_MODULE_UPDATE.md` for the academic-year fee setup, individual student fee overrides, verified payment recording, database migration, API routes, and legacy browser payment import instructions.
