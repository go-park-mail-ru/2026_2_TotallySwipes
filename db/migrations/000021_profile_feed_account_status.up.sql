BEGIN;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'profile_app') THEN
        GRANT SELECT (id, is_disabled) ON TABLE public."user" TO profile_app;
    END IF;
END;
$$;

COMMIT;
