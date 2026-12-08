\set ON_ERROR_STOP on

BEGIN;

DO $$
DECLARE
    service_role text;
BEGIN
    FOREACH service_role IN ARRAY ARRAY[
        'auth_app', 'profile_app', 'matching_app', 'chat_app', 'onlineconf_app', 'monitor'
    ]
    LOOP
        IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = service_role) THEN
            EXECUTE format(
                'CREATE ROLE %I LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS',
                service_role
            );
        END IF;
    END LOOP;
END;
$$;

-- Лимит роли = 2 × пул сервиса + запас, т.к. при деплое работают старая и новая версии.
-- Сумма лимитов 115, это меньше max_connections 150 минус 5 резервных.
ALTER ROLE auth_app       CONNECTION LIMIT 25;  -- пул 10
ALTER ROLE profile_app    CONNECTION LIMIT 25;  -- пул 10
ALTER ROLE matching_app   CONNECTION LIMIT 25;  -- пул 10
ALTER ROLE chat_app       CONNECTION LIMIT 25;  -- пул 10
ALTER ROLE onlineconf_app CONNECTION LIMIT 12;  -- пул 5
ALTER ROLE monitor        CONNECTION LIMIT 3;   -- postgres_exporter

-- Таймауты сервисов. gRPC-запрос и так отваливается через 5 с, дольше выполнять SQL незачем.
-- lock_timeout: не ждём чужую блокировку больше 2 с.
-- idle_in_transaction_session_timeout: закрываем сессию, если транзакцию забыли закрыть.
DO $$
DECLARE
    service_role text;
BEGIN
    FOREACH service_role IN ARRAY ARRAY[
        'auth_app', 'profile_app', 'matching_app', 'chat_app', 'onlineconf_app'
    ]
    LOOP
        EXECUTE format('ALTER ROLE %I SET statement_timeout = %L', service_role, '5s');
        EXECUTE format('ALTER ROLE %I SET lock_timeout = %L', service_role, '2s');
        EXECUTE format('ALTER ROLE %I SET idle_in_transaction_session_timeout = %L', service_role, '15s');
    END LOOP;
END;
$$;

-- Мониторинг только читает статистику.
ALTER ROLE monitor SET statement_timeout = '10s';
ALTER ROLE monitor SET lock_timeout = '1s';
-- pg_stat_statements установлен в схему monitoring (db/security/monitoring.sql).
ALTER ROLE monitor SET search_path = monitoring, pg_catalog;

COMMIT;
