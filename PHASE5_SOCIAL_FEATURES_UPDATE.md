# HallEase Phase 5 — Requested Community Improvements

This update is limited to the four requested Community/Notification changes:

1. Clicking a comment/reaction notification opens its related post. Comment notifications scroll to and highlight the exact comment.
2. Deleting a comment automatically deletes only the notifications linked to that comment. Replies remain visible; if their parent is deleted, they become top-level comments.
3. Users can reply to comments. Replies appear nested under their parent comment, and the parent commenter (plus the post owner when different) receives a notification.
4. Comment and reply composers include an emoji picker.

The existing login, dining, payments, notices, complaints, profile, and other pages/features are otherwise retained.

## Important: one-time database migration

The reply and notification deep-link fields require two additive columns and their foreign keys. The migration is intentionally separate from `schema.sql` because the existing Community tables are owned by a different PostgreSQL role than the backend login role. Do not run it as `hallease_user` unless that role owns the Community tables.

From the extracted project root, run:

```bash
psql -d hallease_db -f backend/phase5_replies_deeplinks.sql
```

Run this as a PostgreSQL superuser or as a role that owns both `public.community_comments` and `public.notifications`. If PostgreSQL reports `must be owner of table community_comments`, stop and rerun the same command using the correct owner/superuser account. Do not change table ownership or drop any tables.

The migration:
- adds `community_comments.parent_comment_id` with `ON DELETE SET NULL`;
- adds `notifications.comment_id` with `ON DELETE CASCADE`;
- creates supporting indexes;
- does not delete or rewrite existing posts, comments, reactions, or notifications.

## Install and run

1. Extract this ZIP into a new folder; keep the current working project unchanged.
2. Copy your existing private `backend/.env` into the extracted project's `backend/` folder. The ZIP intentionally excludes `.env` so credentials are not redistributed.
3. Run the one-time migration above.
4. In Terminal 1:

```bash
cd backend
go test ./...
go run .
```

5. In Terminal 2, from the project root:

```bash
python3 -m http.server 5500
```

6. Open `http://localhost:5500/index.html`.

## Manual acceptance checks

- Click a comment notification: `feed.html` opens the post and scrolls/highlights the comment.
- Click a reaction notification: `feed.html` opens the related post.
- Delete a comment: only notifications tied to that comment are removed; unrelated notifications remain.
- Reply to a comment: reply appears nested and a reply notification is created.
- Open the emoji picker in both a new comment and a reply; selecting an emoji inserts it at the text cursor.
