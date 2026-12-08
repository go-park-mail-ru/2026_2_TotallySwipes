#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/../.."
source scripts/db-checks/stand.sh

if [[ $# -lt 1 || $# -gt 2 ]]; then
  echo "Использование: bash scripts/db-checks/load.sh {read-history|send-message|all} [STAY_ALIVE]"
  exit 1
fi

test_type="$1"
stay_alive=0

case "$test_type" in
  read-history|send-message|all) ;;
  *) echo "Неизвестный сценарий: $test_type"; exit 1 ;;
esac

if [[ $# == 2 ]]; then

  if [[ "$2" != STAY_ALIVE ]]; then
    echo "Второй аргумент может быть только STAY_ALIVE"
    exit 1
  fi

  stay_alive=1
fi

initialize_stand load "$stay_alive"
start_database
start_monitoring

# Каждый дочерний сценарий получает имя уже подготовленного стенда.
case "$test_type" in

  read-history)
    bash scripts/db-checks/pgbench/read-history.sh "$project"
    ;;

  send-message)
    bash scripts/db-checks/pgbench/send-message.sh "$project"
    ;;

  all)
    bash scripts/db-checks/pgbench/read-history.sh "$project"
    bash scripts/db-checks/pgbench/send-message.sh "$project"
    ;;
esac

# Наблюдения после нагрузки: какие запросы заняли время БД, кеш, блокировки и временные файлы.
stats_file="$(dirname "$log_file")/pg-stats.txt"
sql monitor monitor_test_only -P pager=off > "$stats_file" <<'SQL'
\echo 'Топ-10 запросов по суммарному времени (pg_stat_statements)'
SELECT "user" AS role, calls,
       round(total_exec_time::numeric, 1) AS total_ms,
       round(mean_exec_time::numeric, 3) AS mean_ms,
       round(100.0 * shared_blks_hit / nullif(shared_blks_hit + shared_blks_read, 0), 2) AS cache_hit_pct,
       left(regexp_replace(query, '\s+', ' ', 'g'), 90) AS query
FROM (
    SELECT s.*, r.rolname AS "user"
    FROM pg_stat_statements AS s
    JOIN pg_roles AS r ON r.oid = s.userid
    WHERE s.dbid = (SELECT oid FROM pg_database WHERE datname = current_database())
) AS statements
ORDER BY total_exec_time DESC
LIMIT 10;

\echo 'Статистика базы'
SELECT xact_commit, xact_rollback, deadlocks, conflicts, temp_files, temp_bytes,
       round(100.0 * blks_hit / nullif(blks_hit + blks_read, 0), 2) AS cache_hit_pct
FROM pg_stat_database
WHERE datname = current_database();
SQL
cat "$stats_file"

echo "PASS: нагрузочное тестирование завершено"
