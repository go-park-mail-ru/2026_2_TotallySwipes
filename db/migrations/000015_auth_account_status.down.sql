BEGIN;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'auth_app') THEN
        REVOKE SELECT (is_disabled) ON TABLE public."user" FROM auth_app;
    END IF;
END;
$$;

COMMIT;
