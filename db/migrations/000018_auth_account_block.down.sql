BEGIN;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'auth_app') THEN
        REVOKE UPDATE (is_disabled, updated_at) ON TABLE public."user" FROM auth_app;
        REVOKE SELECT ON TABLE onlineconf.admin FROM auth_app;
        REVOKE USAGE ON SCHEMA onlineconf FROM auth_app;
    END IF;
END;
$$;

COMMIT;
