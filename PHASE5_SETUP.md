# HallEase Phase 5 — Community & Notifications

This update adds PostgreSQL-backed Community Feed and Notifications to the uploaded
`project_250(main) 9` source. Existing non-Phase-5 files are retained; `backend/.env`
is deliberately excluded from the ZIP.

## Included

- Community post list/create/update/delete.
- Image upload (JPG, PNG, WebP; maximum 5 MB).
- One reaction per user per post (👍 ❤️ 😂 😮); clicking the same reaction removes it.
- Comment list/create/delete.
- Server-side ownership checks using the authenticated JWT user ID.
- Notification creation for reactions/comments on another user's post.
- Own-notification list, unread count, mark-one-read and mark-all-read APIs.
- Feed and notification pages switched from demo/localStorage records to authenticated APIs.
- Additive, repeatable SQL migration; no DROP/TRUNCATE statements.

## Before installing

1. Keep your original extracted project folder unchanged.
2. Keep the verified database dump `hallease_db_before_phase5_local.dump` in a safe location.
3. Extract this ZIP into a new folder, not over your working folder.
4. Copy your existing `backend/.env` into the new folder's `backend/` directory. Do not share it.
5. Compare the new folder with your working copy before replacing files.

## Database permissions

The current Community tables were created by a different PostgreSQL owner in the supplied
environment. The backend role needs table CRUD privileges and sequence usage. The permission
script `backend/phase5_permissions.sql` contains GRANT statements only. Run it as the table
owner or a PostgreSQL superuser if permissions are not already granted.

The uploaded working database already had the Community table permissions granted during
the guided setup. Still verify with:

```sql
SELECT
  has_table_privilege('hallease_user','public.community_posts','SELECT,INSERT,UPDATE,DELETE') AS posts_access,
  has_table_privilege('hallease_user','public.community_comments','SELECT,INSERT,UPDATE,DELETE') AS comments_access,
  has_table_privilege('hallease_user','public.community_reactions','SELECT,INSERT,UPDATE,DELETE') AS reactions_access;
```

All three should be `t`. Sequence permissions can be checked with:

```sql
SELECT
  has_sequence_privilege('hallease_user','public.community_posts_id_seq','USAGE') AS posts_seq,
  has_sequence_privilege('hallease_user','public.community_comments_id_seq','USAGE') AS comments_seq,
  has_sequence_privilege('hallease_user','public.community_reactions_id_seq','USAGE') AS reactions_seq;
```

## Run

In Terminal 1:

```bash
cd backend
go test ./...
go run .
```

In Terminal 2, from the project root:

```bash
python3 -m http.server 5500
```

Open `http://localhost:5500/index.html`.

## API endpoints

All Phase 5 endpoints require the existing Bearer JWT authentication:

- `GET /api/community/posts`
- `POST /api/community/posts`
- `PUT /api/community/posts/:id`
- `DELETE /api/community/posts/:id`
- `POST /api/community/posts/:id/reactions`
- `GET /api/community/posts/:id/comments`
- `POST /api/community/posts/:id/comments`
- `DELETE /api/community/comments/:id`
- `POST /api/community/upload`
- `GET /api/notifications`
- `GET /api/notifications/unread-count`
- `PUT /api/notifications/:id/read`
- `PUT /api/notifications/read-all`

## Verification note

The project was inspected and the modified Go files were formatted with `gofmt`; the modified
JavaScript files passed Node syntax checks. The build/test suite could not be executed in this
artifact environment because the uploaded project requires Go 1.26.0 while the available
toolchain is Go 1.23.2 and downloading Go 1.26.0 is blocked. Run `go test ./...` on the MacBook
with the project's required Go version before using it with your live database.
