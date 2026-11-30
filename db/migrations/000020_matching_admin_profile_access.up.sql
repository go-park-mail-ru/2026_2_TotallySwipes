BEGIN;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'matching_app') THEN
        GRANT USAGE ON SCHEMA onlineconf TO matching_app;
        GRANT SELECT (user_id) ON TABLE onlineconf.admin TO matching_app;
    END IF;
END;
$$;

COMMIT;
