BEGIN;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'auth_app') THEN
        -- Auth блокирует аккаунты по решению администратора.
        GRANT UPDATE (is_disabled, updated_at) ON TABLE public."user" TO auth_app;

        -- Auth обращается к схеме с таблицей администраторов.
        GRANT USAGE ON SCHEMA onlineconf TO auth_app;

        -- Auth проверяет права администратора перед блокировкой.
        GRANT SELECT ON TABLE onlineconf.admin TO auth_app;
    END IF;
END;
$$;

COMMIT;
