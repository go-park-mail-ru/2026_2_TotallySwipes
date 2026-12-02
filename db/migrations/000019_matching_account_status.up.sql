BEGIN;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'matching_app') THEN
        GRANT SELECT (is_disabled) ON TABLE public."user" TO matching_app;
    END IF;
END;
$$;

COMMIT;
