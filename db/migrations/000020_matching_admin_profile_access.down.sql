BEGIN;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'matching_app') THEN
        REVOKE SELECT (user_id) ON TABLE onlineconf.admin FROM matching_app;
        REVOKE USAGE ON SCHEMA onlineconf FROM matching_app;
    END IF;
END;
$$;

COMMIT;
