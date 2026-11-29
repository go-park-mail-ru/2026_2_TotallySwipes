BEGIN;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'auth_app') THEN
        -- Auth проверяет блокировку аккаунта при входе.
        GRANT SELECT (is_disabled) ON TABLE public."user" TO auth_app;
    END IF;
END;
$$;

COMMIT;
