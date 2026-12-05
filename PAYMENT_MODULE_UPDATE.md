# HallEase Payment Module Update

## What changed
- Replaced the browser-localStorage payment demo in `admin-payments.html`, `payments.html`, and the student `dashboard.html` payment summary with PostgreSQL-backed APIs.
- Added academic-year fee settings. Payment Admin (`admin_payment`) and Provost can set the standard annual fee and deadline.
- Added per-student annual fee overrides. Removing an override restores the standard fee.
- Added payment transaction entry with receipt number, date, method, optional transaction ID and remarks.
- Supports partial payments. The backend calculates total paid, remaining due and status (`Unpaid`, `Partial`, `Paid`) from saved transactions.
- Student payment page and dashboard read the same API summary, so a saved admin payment appears after refresh.
- Saving a payment creates a notification for that student.
- Added payment summary to the admin dashboard for roles permitted to manage payments.
- Added unit tests for academic-year validation and payment status.
- Added a one-time, idempotent legacy import button if the current admin browser has a previously saved `hallease_payments_v2` localStorage key. It imports only explicitly saved transactions, skips duplicate receipt numbers, and does not delete the original localStorage data. It does not import the sample seed data in `js/data.js`.

## Database
`backend/schema.sql` now additively creates:
- `payment_fee_settings`
- `payment_student_fees`
- `payment_records`

No existing tables or rows are dropped. The payment tables did not exist in the supplied project schema. Legacy browser transactions, if present, can be imported from the old Payment Admin browser using the legacy import section.

## API routes
Student:
- `GET /api/payments/me`

Payment Admin / Provost:
- `GET /api/admin/payments/settings?academic_year=YYYY-YYYY`
- `PUT /api/admin/payments/settings`
- `GET /api/admin/payments/students?academic_year=YYYY-YYYY&q=`
- `GET /api/admin/payments/students/:id?academic_year=YYYY-YYYY`
- `PUT /api/admin/payments/students/:id/fee`
- `DELETE /api/admin/payments/students/:id/fee?academic_year=YYYY-YYYY`
- `POST /api/admin/payments/records`
- `GET /api/admin/payments/records?academic_year=YYYY-YYYY&q=`
- `POST /api/admin/payments/legacy-import`

All admin endpoints require Provost or Payment Admin role. Student summary is restricted to the authenticated student.

## Run on macOS
1. Extract the ZIP and open the project folder.
2. Ensure `backend/.env` has the existing valid `DATABASE_URL` and `JWT_SECRET` values.
3. Start the backend:
   ```bash
   cd backend
   gofmt -w payment.go payment_test.go main.go
   go test -count=1 ./...
   go run .
   ```
4. The existing `main.go` applies `schema.sql` at startup. This creates the payment tables without deleting existing data.
5. Log in as Payment Admin or Provost. Open Payments, set an academic year (e.g. `2026-2027`), standard fee and deadline, then save.
6. Optionally import saved legacy transactions from the same browser that previously used the old Payment Admin page.
7. Record a test payment using a real student registration number and a unique receipt number.
8. Log in as that student and verify the Dashboard and Payments page show the new paid amount, due and status.

## Important
- No online payment gateway is included. This is an in-person receipt verification workflow.
- The student status is computed from verified transactions saved by Payment Admin/Provost.
- Payment records cannot exceed the currently calculated due through the normal entry API.
- Changing the annual fee or an individual fee recalculates the due balance; it does not rewrite or delete old transactions.
- The project archive contains no live database, so the database migration and real account integration must be verified on the user's Mac.


## Compatibility with the pre-existing payment table

The existing `public.payment_records` table belongs to the earlier payment workflow
(`user_id`, `payment_reference`, `status`, etc.). It is intentionally left untouched.
The academic-year fee and hall-office receipt workflow uses a separate additive table,
`public.payment_transactions`, so existing payment rows and their schema are preserved.
