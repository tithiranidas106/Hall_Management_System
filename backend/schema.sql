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
