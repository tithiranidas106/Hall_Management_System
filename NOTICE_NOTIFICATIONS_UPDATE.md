# Notice Publishing and Student Notifications

## Who can publish
The existing role policy is preserved: Provost and Maintenance Admin can create, edit,
and delete notices. Other roles remain read-only for the Notice API.

## What happens when a notice is published
The backend creates the notice and one notification for every current account whose
`users.role` is `student`, in the same PostgreSQL transaction. If notification creation
fails, the transaction is rolled back so the system does not publish a notice without
its student alerts.

The notification stores `notice_id`, `actor_user_id`, `recipient_user_id`, and a message.
Students can click the notification to open `notices.html?notice=<id>`, where the notice
is scrolled into view and highlighted.

## Database
The additive, repeatable changes are included in `backend/schema.sql`:
- `notifications.notice_id` with `ON DELETE CASCADE`
- indexes for notice-linked notifications
- ensures the existing `comment_id` column used by Community notifications is present

No existing notice, user, or notification rows are deleted. The schema is applied by
the backend at startup using the configured database connection.

## Local verification
From `backend/`:
```bash
go test ./...
go run .
```
The repository requires Go 1.26.0 as specified in `backend/go.mod`.
