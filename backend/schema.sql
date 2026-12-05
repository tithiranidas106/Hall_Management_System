-- HallEase users table. Safe to run many times; main.go runs it at start-up.
-- It never deletes rows. Everything below the CREATE TABLE is a migration for databases that
-- were created earlier (CREATE TABLE IF NOT EXISTS does not change an existing table).

CREATE TABLE IF NOT EXISTS public.users (
    id                  BIGSERIAL PRIMARY KEY,
    name                VARCHAR(100) NOT NULL,
    registration_number VARCHAR(50)  NOT NULL UNIQUE,   -- login ID (students: reg no; staff/admins: e.g. provost01)
    phone               VARCHAR(20)  NOT NULL,
    email               VARCHAR(150) NOT NULL UNIQUE,
    department          VARCHAR(100) NOT NULL DEFAULT '',
    session             VARCHAR(20)  NOT NULL DEFAULT '',
    password_hash       TEXT         NOT NULL,
    role                VARCHAR(20)  NOT NULL DEFAULT 'student',
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    room_number         VARCHAR(20)  NOT NULL DEFAULT ''
);

-- older databases: room_number did not exist
ALTER TABLE public.users ADD COLUMN IF NOT EXISTS room_number VARCHAR(20) NOT NULL DEFAULT '';
ALTER TABLE public.users ALTER COLUMN role SET DEFAULT 'student';

-- older databases: make sure registration numbers and e-mails are unique (case-insensitive for e-mail).
-- If old rows already contain duplicates the index cannot be built; a WARNING is printed and
-- nothing is deleted. Clean the duplicates by hand, then restart the server.
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_index i
        WHERE i.indrelid = 'public.users'::regclass AND i.indisunique AND i.indnatts = 1
          AND i.indpred IS NULL AND i.indexprs IS NULL
          AND (SELECT a.attname FROM pg_attribute a WHERE a.attrelid = i.indrelid AND a.attnum = i.indkey[0]) = 'registration_number'
    ) THEN
        CREATE UNIQUE INDEX users_registration_number_uq ON public.users (registration_number);
    END IF;
EXCEPTION WHEN OTHERS THEN
    RAISE WARNING 'users.registration_number is not unique: %', SQLERRM;
END $$;


-- Personnel account IDs are normalized to lowercase by the API. This additional
-- case-insensitive index also protects IDs created by other clients. Existing rows
-- are never deleted; if legacy case-variant duplicates exist, the warning is logged.
DO $$
BEGIN
    CREATE UNIQUE INDEX IF NOT EXISTS users_registration_number_lower_uq
        ON public.users (lower(registration_number));
EXCEPTION WHEN OTHERS THEN
    RAISE WARNING 'users.registration_number is not unique case-insensitively: %', SQLERRM;
END $$;

DO $$
BEGIN
    CREATE UNIQUE INDEX IF NOT EXISTS users_email_lower_uq ON public.users (lower(email));
EXCEPTION WHEN OTHERS THEN
    RAISE WARNING 'users.email is not unique (case-insensitive): %', SQLERRM;
END $$;

-- role must be one of the known roles. NOT VALID = applies to new rows, existing rows are not rewritten.
DO $$
BEGIN
    ALTER TABLE public.users DROP CONSTRAINT IF EXISTS users_role_check;
    ALTER TABLE public.users ADD CONSTRAINT users_role_check
        CHECK (role IN ('student','provost','admin_dining','admin_payment','admin_maintenance','staff','security')) NOT VALID;
EXCEPTION WHEN OTHERS THEN
    RAISE WARNING 'could not update users_role_check: %', SQLERRM;
END $$;

-- student profile: picture reference (file name only, the file lives in UPLOAD_DIR) and a counter
-- that invalidates old login tokens when the password changes.
ALTER TABLE public.users ADD COLUMN IF NOT EXISTS profile_picture VARCHAR(64);
ALTER TABLE public.users ADD COLUMN IF NOT EXISTS token_version INTEGER NOT NULL DEFAULT 0;

-- Notice board. Safe to run many times; never drops or rewrites existing rows.
-- created_by keeps the real author's id (the name is read from users with a JOIN). If the author's
-- account is ever deleted the notice stays and created_by becomes NULL.
CREATE TABLE IF NOT EXISTS public.notices (
    id          BIGSERIAL PRIMARY KEY,
    title       VARCHAR(200) NOT NULL,
    category    VARCHAR(50)  NOT NULL,
    body        TEXT         NOT NULL,
    created_by  BIGINT REFERENCES public.users(id) ON DELETE SET NULL,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

ALTER TABLE public.notices
ADD COLUMN IF NOT EXISTS category VARCHAR(50)
NOT NULL DEFAULT 'General';

-- Upgrade older notice tables without deleting legacy columns or rows.
-- Some earlier versions stored the author in author_id; copy valid references into created_by.
ALTER TABLE public.notices ADD COLUMN IF NOT EXISTS created_by BIGINT;
ALTER TABLE public.notices ADD COLUMN IF NOT EXISTS created_at TIMESTAMPTZ NOT NULL DEFAULT NOW();
ALTER TABLE public.notices ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW();

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'public' AND table_name = 'notices' AND column_name = 'author_id'
    ) THEN
        -- Keep legacy author_id values, but allow new writes to use created_by only.
        ALTER TABLE public.notices ALTER COLUMN author_id DROP NOT NULL;
        UPDATE public.notices n
        SET created_by = n.author_id
        FROM public.users u
        WHERE n.created_by IS NULL AND n.author_id = u.id;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'public.notices'::regclass
          AND conname = 'notices_created_by_fkey'
    ) THEN
        ALTER TABLE public.notices
            ADD CONSTRAINT notices_created_by_fkey
            FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL NOT VALID;
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS notices_created_at_idx ON public.notices (created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS notices_category_idx   ON public.notices (category);

-- Complaint box. Safe to run many times; never drops or rewrites existing rows.
-- student_id = the student who submitted it (always taken from the login token). If that account is
-- ever deleted the complaint stays and student_id becomes NULL. responded_by = the admin who wrote
-- the current response. status is one of Pending / Open / Resolved.
CREATE TABLE IF NOT EXISTS public.complaints (
    id             BIGSERIAL PRIMARY KEY,
    student_id     BIGINT REFERENCES public.users(id) ON DELETE SET NULL,
    category       VARCHAR(50)  NOT NULL,
    subject        VARCHAR(80)  NOT NULL,
    location       VARCHAR(60)  NOT NULL DEFAULT '',
    description    TEXT         NOT NULL,
    status         VARCHAR(20)  NOT NULL DEFAULT 'Pending' CHECK (status IN ('Pending', 'Open', 'Resolved')),
    admin_response TEXT         NOT NULL DEFAULT '',
    responded_by   BIGINT REFERENCES public.users(id) ON DELETE SET NULL,
    responded_at   TIMESTAMPTZ,
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

-- Migration for existing complaints table
ALTER TABLE public.complaints
ADD COLUMN IF NOT EXISTS student_id BIGINT
REFERENCES public.users(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS complaints_student_idx ON public.complaints (student_id, created_at DESC);
CREATE INDEX IF NOT EXISTS complaints_created_at_idx ON public.complaints (created_at DESC, id DESC);

-- Complaint assignment. assigned_to = the Staff member working on it, assigned_by = the Provost / Maintenance
-- Admin who made the (re)assignment, assigned_at = when. All NULL while unassigned. Safe to run many times.
ALTER TABLE public.complaints ADD COLUMN IF NOT EXISTS assigned_to BIGINT REFERENCES public.users(id) ON DELETE SET NULL;
ALTER TABLE public.complaints ADD COLUMN IF NOT EXISTS assigned_by BIGINT REFERENCES public.users(id) ON DELETE SET NULL;
ALTER TABLE public.complaints ADD COLUMN IF NOT EXISTS assigned_at TIMESTAMPTZ;
CREATE INDEX IF NOT EXISTS complaints_assigned_idx ON public.complaints (assigned_to, created_at DESC);

-- Complaint status normalisation (safe to run many times, keeps every row). A complaints table created by an
-- older version of this file can hold other spellings ('pending', 'OPEN', ' Resolved ', 'In Progress'...) and an
-- old CHECK constraint that rejects 'Open' / 'Resolved' when Staff update a status. CREATE TABLE IF NOT EXISTS
-- never upgrades such a table, so it is repaired here: drop any CHECK on status, map every stored value onto
-- Pending / Open / Resolved, then put the one canonical constraint back.
DO $$
DECLARE r record;
BEGIN
    FOR r IN
        SELECT con.conname
        FROM pg_constraint con
        WHERE con.conrelid = 'public.complaints'::regclass
          AND con.contype = 'c'
          AND pg_get_constraintdef(con.oid) ILIKE '%status%'
    LOOP
        EXECUTE format('ALTER TABLE public.complaints DROP CONSTRAINT %I', r.conname);
    END LOOP;

    UPDATE public.complaints
    SET status = CASE
            WHEN lower(btrim(status)) IN ('open', 'in progress', 'in_progress', 'inprogress', 'assigned') THEN 'Open'
            WHEN lower(btrim(status)) IN ('resolved', 'closed', 'done', 'completed') THEN 'Resolved'
            ELSE 'Pending'
        END
    WHERE status NOT IN ('Pending', 'Open', 'Resolved');

    ALTER TABLE public.complaints ALTER COLUMN status SET DEFAULT 'Pending';
    ALTER TABLE public.complaints ADD CONSTRAINT complaints_status_check CHECK (status IN ('Pending', 'Open', 'Resolved'));
END $$;


-- Phase 5: community and activity notifications.
-- Additive and repeatable: existing posts/comments/reactions/notifications are preserved.
CREATE TABLE IF NOT EXISTS public.community_posts (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    type VARCHAR(30) NOT NULL,
    text TEXT NOT NULL DEFAULT '',
    price INTEGER CHECK (price IS NULL OR price >= 0),
    img TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE TABLE IF NOT EXISTS public.community_comments (
    id BIGSERIAL PRIMARY KEY,
    post_id BIGINT NOT NULL REFERENCES public.community_posts(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    text TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE TABLE IF NOT EXISTS public.community_reactions (
    id BIGSERIAL PRIMARY KEY,
    post_id BIGINT NOT NULL REFERENCES public.community_posts(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    emoji VARCHAR(10) NOT NULL CHECK (emoji IN ('👍','❤️','😂','😮')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(post_id,user_id)
);

-- Existing installations may use recipient_user_id for notification ownership.
CREATE TABLE IF NOT EXISTS public.notifications (
    id BIGSERIAL PRIMARY KEY,
    recipient_user_id BIGINT NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    actor_user_id BIGINT REFERENCES public.users(id) ON DELETE SET NULL,
    post_id BIGINT REFERENCES public.community_posts(id) ON DELETE SET NULL,
    notice_id BIGINT REFERENCES public.notices(id) ON DELETE CASCADE,
    comment_id BIGINT REFERENCES public.community_comments(id) ON DELETE CASCADE,
    message TEXT NOT NULL,
    is_read BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
ALTER TABLE public.notifications ADD COLUMN IF NOT EXISTS actor_user_id BIGINT REFERENCES public.users(id) ON DELETE SET NULL;
ALTER TABLE public.notifications ADD COLUMN IF NOT EXISTS post_id BIGINT REFERENCES public.community_posts(id) ON DELETE SET NULL;
ALTER TABLE public.notifications ADD COLUMN IF NOT EXISTS notice_id BIGINT REFERENCES public.notices(id) ON DELETE CASCADE;
ALTER TABLE public.notifications ADD COLUMN IF NOT EXISTS comment_id BIGINT REFERENCES public.community_comments(id) ON DELETE CASCADE;
ALTER TABLE public.notifications ADD COLUMN IF NOT EXISTS message TEXT NOT NULL DEFAULT '';
ALTER TABLE public.notifications ADD COLUMN IF NOT EXISTS is_read BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE public.notifications ADD COLUMN IF NOT EXISTS created_at TIMESTAMPTZ NOT NULL DEFAULT NOW();
CREATE INDEX IF NOT EXISTS notifications_recipient_idx ON public.notifications(recipient_user_id,created_at DESC);
CREATE INDEX IF NOT EXISTS notifications_notice_idx ON public.notifications(notice_id) WHERE notice_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS notifications_comment_idx ON public.notifications(comment_id) WHERE comment_id IS NOT NULL;


-- Late-entry records. Security guards create records; students can read only their own.
-- This migration is additive and repeatable, and preserves all existing application data.
CREATE TABLE IF NOT EXISTS public.late_entry_records (
    id BIGSERIAL PRIMARY KEY,
    student_id BIGINT NOT NULL REFERENCES public.users(id) ON DELETE RESTRICT,
    recorded_by BIGINT NOT NULL REFERENCES public.users(id) ON DELETE RESTRICT,
    reason VARCHAR(500) NOT NULL DEFAULT 'Not specified',
    entry_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS late_entry_records_entry_at_idx
    ON public.late_entry_records (entry_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS late_entry_records_student_idx
    ON public.late_entry_records (student_id, entry_at DESC);


-- Payment management: academic-year fee settings, per-student overrides and verified transactions.
-- Additive and repeatable. Existing users and all existing application data are preserved.
CREATE TABLE IF NOT EXISTS public.payment_fee_settings (
    id BIGSERIAL PRIMARY KEY,
    academic_year VARCHAR(9) NOT NULL UNIQUE,
    annual_fee BIGINT NOT NULL CHECK (annual_fee >= 0),
    deadline DATE,
    description VARCHAR(500) NOT NULL DEFAULT '',
    is_active BOOLEAN NOT NULL DEFAULT FALSE,
    created_by BIGINT REFERENCES public.users(id) ON DELETE SET NULL,
    updated_by BIGINT REFERENCES public.users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT payment_fee_settings_year_check CHECK (academic_year ~ '^[0-9]{4}-[0-9]{4}$')
);
CREATE UNIQUE INDEX IF NOT EXISTS payment_fee_settings_one_active_idx
    ON public.payment_fee_settings(is_active) WHERE is_active=TRUE;

CREATE TABLE IF NOT EXISTS public.payment_student_fees (
    id BIGSERIAL PRIMARY KEY,
    student_id BIGINT NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    academic_year VARCHAR(9) NOT NULL,
    annual_fee BIGINT NOT NULL CHECK (annual_fee >= 0),
    note VARCHAR(500) NOT NULL DEFAULT '',
    created_by BIGINT REFERENCES public.users(id) ON DELETE SET NULL,
    updated_by BIGINT REFERENCES public.users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(student_id,academic_year),
    CONSTRAINT payment_student_fees_year_check CHECK (academic_year ~ '^[0-9]{4}-[0-9]{4}$')
);
CREATE INDEX IF NOT EXISTS payment_student_fees_year_idx
    ON public.payment_student_fees(academic_year,student_id);

CREATE TABLE IF NOT EXISTS public.payment_transactions (
    id BIGSERIAL PRIMARY KEY,
    student_id BIGINT NOT NULL REFERENCES public.users(id) ON DELETE RESTRICT,
    academic_year VARCHAR(9) NOT NULL,
    amount BIGINT NOT NULL CHECK (amount > 0),
    paid_at DATE NOT NULL,
    receipt_number VARCHAR(100) NOT NULL,
    method VARCHAR(30) NOT NULL,
    transaction_id VARCHAR(100) NOT NULL DEFAULT '',
    remarks VARCHAR(500) NOT NULL DEFAULT '',
    recorded_by BIGINT NOT NULL REFERENCES public.users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT payment_transactions_method_check CHECK (method IN ('Cash','bKash','Nagad','Bank Transfer','Other')),
    CONSTRAINT payment_transactions_year_check CHECK (academic_year ~ '^[0-9]{4}-[0-9]{4}$')
);
CREATE UNIQUE INDEX IF NOT EXISTS payment_transactions_receipt_lower_uq
    ON public.payment_transactions(lower(receipt_number));
CREATE INDEX IF NOT EXISTS payment_transactions_student_year_idx
    ON public.payment_transactions(student_id,academic_year,paid_at DESC,id DESC);
CREATE INDEX IF NOT EXISTS payment_transactions_year_date_idx
    ON public.payment_transactions(academic_year,paid_at DESC,id DESC);
