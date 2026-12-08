\set ON_ERROR_STOP on

-- Выполняется администратором после roles.sql и grants.sql.
-- pg_stat_statements требует shared_preload_libraries (deploy/postgres/postgresql.conf).

BEGIN;

-- Отдельная схема, чтобы сервисы не видели тексты чужих запросов.
CREATE SCHEMA IF NOT EXISTS monitoring;
REVOKE ALL ON SCHEMA monitoring FROM PUBLIC;
GRANT USAGE ON SCHEMA monitoring TO monitor;

-- Сбросить статистику (pg_stat_statements_reset) может только суперпользователь.
CREATE EXTENSION IF NOT EXISTS pg_stat_statements WITH SCHEMA monitoring;

COMMIT;
