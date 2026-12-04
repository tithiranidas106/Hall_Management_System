-- HallEase Phase 5: replies and notification deep links.
-- Run once as the owner of community_comments/notifications or a PostgreSQL superuser.
-- Additive only: no existing rows are deleted or rewritten.
BEGIN;

ALTER TABLE public.community_comments
    ADD COLUMN IF NOT EXISTS parent_comment_id BIGINT;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'public.community_comments'::regclass
          AND conname = 'community_comments_parent_comment_id_fkey'
    ) THEN
        ALTER TABLE public.community_comments
            ADD CONSTRAINT community_comments_parent_comment_id_fkey
            FOREIGN KEY (parent_comment_id)
            REFERENCES public.community_comments(id)
            ON DELETE SET NULL;
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS community_comments_parent_idx
    ON public.community_comments(parent_comment_id, created_at, id);

ALTER TABLE public.notifications
    ADD COLUMN IF NOT EXISTS comment_id BIGINT;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'public.notifications'::regclass
          AND conname = 'notifications_comment_id_fkey'
    ) THEN
        ALTER TABLE public.notifications
            ADD CONSTRAINT notifications_comment_id_fkey
            FOREIGN KEY (comment_id)
            REFERENCES public.community_comments(id)
            ON DELETE CASCADE;
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS notifications_comment_idx
    ON public.notifications(comment_id)
    WHERE comment_id IS NOT NULL;

COMMIT;
