-- Run this once as the PostgreSQL table owner or a superuser.
-- It grants the backend role access without changing ownership or existing rows.
GRANT SELECT, INSERT, UPDATE, DELETE
ON TABLE public.community_posts, public.community_comments, public.community_reactions
TO hallease_user;

GRANT USAGE, SELECT
ON SEQUENCE public.community_posts_id_seq,
             public.community_comments_id_seq,
             public.community_reactions_id_seq
TO hallease_user;

GRANT SELECT, INSERT, UPDATE, DELETE
ON TABLE public.notifications
TO hallease_user;

GRANT USAGE, SELECT
ON SEQUENCE public.notifications_id_seq
TO hallease_user;
