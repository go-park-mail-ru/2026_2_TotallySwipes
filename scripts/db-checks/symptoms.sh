#!/usr/bin/env bash
# Устраивает типовые проблемы под ролью chat_app и проверяет, что они обрываются
# по таймаутам и видны в логе и pg_stat_activity:
#   1. ожидание блокировки строки и отмена по lock_timeout;
#   2. взаимная блокировка (deadlock) двух транзакций;
#   3. долгий запрос и отмена по statement_timeout;
#   4. забытая открытая транзакция и idle_in_transaction_session_timeout;
#   5. исчерпание CONNECTION LIMIT роли.
set -euo pipefail

cd "$(dirname "$0")/../.."
source scripts/db-checks/stand.sh

stay_alive=0

if [[ $# -gt 1 || ( $# == 1 && "$1" != STAY_ALIVE ) ]]; then
  echo "Использование: bash scripts/db-checks/symptoms.sh [STAY_ALIVE]"
  exit 1
fi

if [[ $# == 1 ]]; then
  stay_alive=1
fi

initialize_stand symptoms "$stay_alive"
start_database
start_monitoring

out_dir="$(dirname "$log_file")"
failures=0

app() {
  # Сессия сервиса чатов с собственным application_name, видимым в pg_stat_activity и логах.
  local name="$1"
  shift
  PGAPPNAME="symptoms-$name" sql chat_app chat_app_test_only "$@"
}

monitor() {
  sql monitor monitor_test_only "$@"
}

check() {
  local description="$1"
  local pattern="$2"
  local file="$3"

  if grep -Eq "$pattern" "$file"; then
    echo "PASS: $description"
  else
    echo "FAIL: $description (не найдено «$pattern» в $file)"
    failures=$((failures + 1))
  fi
}

activity_snapshot() {
  # Что видит администратор во время инцидента: кто ждёт, кого и сколько.
  monitor -P pager=off -c "
    SELECT pid, application_name AS app, state, wait_event_type AS wait_type, wait_event,
           pg_blocking_pids(pid) AS blocked_by,
           round(extract(epoch FROM now() - xact_start)::numeric, 1) AS xact_seconds,
           left(regexp_replace(query, '\s+', ' ', 'g'), 70) AS query
    FROM pg_stat_activity
    WHERE datname = current_database() AND application_name LIKE 'symptoms-%'
    ORDER BY application_name;" | tee "$out_dir/$1"
}

deadlocks() {
  monitor -Atc "SELECT deadlocks FROM pg_stat_database WHERE datname = current_database();"
}

echo "Подготовка: 10 тестовых чатов"
sql access_admin admin_test_only < scripts/db-checks/pgbench/prepare.sql > /dev/null

echo
echo "=== 1. Ожидание блокировки и lock_timeout ==="
# Держатель блокирует строку счётчика чата на 4 секунды, как медленная транзакция отправки.
app holder -c "BEGIN;
  UPDATE public.chat_sequence SET last_seq = last_seq WHERE chat_id = 900000001;
  SELECT pg_sleep(4);
  COMMIT;" > "$out_dir/1-holder.log" 2>&1 &
holder_pid=$!
sleep 0.5

# Отправка сообщения в тот же чат ждёт строку; lock_timeout = 2s роли chat_app.
app waiter -c "UPDATE public.chat_sequence SET last_seq = last_seq + 1 WHERE chat_id = 900000001;" \
  > "$out_dir/1-waiter.log" 2>&1 &
waiter_pid=$!
sleep 1.2
activity_snapshot 1-activity.txt

wait "$waiter_pid" || true
wait "$holder_pid" || true
check "ожидающая сессия отменена по lock_timeout (SQLSTATE 55P03)" '55P03' "$out_dir/1-waiter.log"
check "держатель блокировки завершил транзакцию" '^COMMIT' "$out_dir/1-holder.log"

echo
echo "=== 2. Deadlock ==="
deadlocks_before=$(deadlocks)
# Две отправки блокируют счётчики двух чатов в противоположном порядке.
app deadlock-a -c "BEGIN;
  UPDATE public.chat_sequence SET last_seq = last_seq + 1 WHERE chat_id = 900000002;
  SELECT pg_sleep(1);
  UPDATE public.chat_sequence SET last_seq = last_seq + 1 WHERE chat_id = 900000003;
  COMMIT;" > "$out_dir/2-a.log" 2>&1 &
a_pid=$!
app deadlock-b -c "BEGIN;
  UPDATE public.chat_sequence SET last_seq = last_seq + 1 WHERE chat_id = 900000003;
  SELECT pg_sleep(1);
  UPDATE public.chat_sequence SET last_seq = last_seq + 1 WHERE chat_id = 900000002;
  COMMIT;" > "$out_dir/2-b.log" 2>&1 &
b_pid=$!
wait "$a_pid" || true
wait "$b_pid" || true
cat "$out_dir/2-a.log" "$out_dir/2-b.log" > "$out_dir/2-both.log"
deadlocks_after=$(deadlocks)

if [[ $(grep -c '40P01' "$out_dir/2-both.log") == 1 && $(grep -c '^COMMIT' "$out_dir/2-both.log") == 1 ]]; then
  echo "PASS: одна транзакция прервана с 40P01, вторая зафиксирована"
else
  echo "FAIL: ожидали ровно один deadlock и один COMMIT"
  failures=$((failures + 1))
fi

echo "pg_stat_database.deadlocks: $deadlocks_before -> $deadlocks_after"
if (( deadlocks_after == deadlocks_before + 1 )); then
  echo "PASS: счётчик deadlock в pg_stat_database увеличился на 1"
else
  echo "FAIL: счётчик deadlock не увеличился на 1"
  failures=$((failures + 1))
fi

echo
echo "=== 3. Долгий запрос и statement_timeout ==="
start=$(date +%s)
app slow -c "SELECT pg_sleep(30);" > "$out_dir/3-slow.log" 2>&1 || true
echo "Запрос завершился через $(( $(date +%s) - start )) с"
check "запрос отменён по statement_timeout (SQLSTATE 57014)" '57014' "$out_dir/3-slow.log"

echo
echo "=== 4. Забытая открытая транзакция ==="
# Сессия начинает транзакцию и «зависает», как сервис, не вызвавший Commit/Rollback.
app idle -v ON_ERROR_STOP=1 > "$out_dir/4-idle.log" 2>&1 <<'SQL' &
BEGIN;
UPDATE public.chat_sequence SET last_seq = last_seq WHERE chat_id = 900000004;
\! sleep 18
SELECT 'сессия всё ещё жива';
SQL
idle_pid=$!
sleep 3
activity_snapshot 4-activity.txt
wait "$idle_pid" || true
check "сессия закрыта по idle_in_transaction_session_timeout (SQLSTATE 25P03)" '25P03' "$out_dir/4-idle.log"

# Если бы сессия осталась жить, этот UPDATE упал бы по lock_timeout.
if app after-idle -c "UPDATE public.chat_sequence SET last_seq = last_seq WHERE chat_id = 900000004;" \
    > "$out_dir/4-after.log" 2>&1; then
  echo "PASS: строка освобождена после закрытия сессии"
else
  echo "FAIL: строка осталась заблокированной"
  failures=$((failures + 1))
fi

echo
echo "=== 5. CONNECTION LIMIT роли ==="
limit=$(monitor -Atc "SELECT rolconnlimit FROM pg_roles WHERE rolname = 'chat_app';")
echo "CONNECTION LIMIT chat_app: $limit"

pool() {
  local clients="$1"
  "${compose[@]}" exec -T -e PGPASSWORD=chat_app_test_only -e "PGAPPNAME=symptoms-pool-$clients" postgres \
    pgbench -h 127.0.0.1 -U chat_app --no-vacuum --client="$clients" --jobs=1 --time=2 \
    --file=/dev/stdin access_test <<< 'SELECT pg_sleep(0.1);'
}

if pool "$limit" > "$out_dir/5-at-limit.log" 2>&1; then
  echo "PASS: $limit соединений (лимит роли) открыты"
else
  echo "FAIL: не удалось открыть $limit соединений"
  failures=$((failures + 1))
fi

pool "$((limit + 1))" > "$out_dir/5-over-limit.log" 2>&1 || true
check "соединение сверх лимита отклонено (too many connections for role)" \
  'too many connections for role "chat_app"' "$out_dir/5-over-limit.log"

# Админ и другие сервисы при этом подключаются: лимит изолирует один сервис от остальных.
allowed_other=$(sql profile_app profile_app_test_only -Atc 'SELECT 1;')
if [[ "$allowed_other" == 1 ]]; then
  echo "PASS: другие роли подключаются, пока chat_app упирается в свой лимит"
fi

echo
echo "=== Логи PostgreSQL ==="
# Даём exporter и Prometheus снять счётчики после сценариев.
sleep 6
"${compose[@]}" logs --no-color postgres > "$out_dir/postgres.log" 2>&1
check "в логе есть ожидание блокировки (log_lock_waits)" 'still waiting for ShareLock' "$out_dir/postgres.log"
check "в логе есть отмена по lock_timeout" 'canceling statement due to lock timeout' "$out_dir/postgres.log"
check "в логе есть deadlock с деталями" 'deadlock detected' "$out_dir/postgres.log"
check "в логе есть отмена по statement_timeout" 'canceling statement due to statement timeout' "$out_dir/postgres.log"
check "в логе есть закрытие по idle-in-transaction" 'idle-in-transaction timeout' "$out_dir/postgres.log"
check "в логе есть отказ по лимиту роли" 'too many connections for role' "$out_dir/postgres.log"
check "в логе есть медленный запрос (log_min_duration_statement)" 'duration: [0-9.]+ ms' "$out_dir/postgres.log"

{
  echo "| Событие в логе | Количество |"
  echo "|---|---:|"
  for pattern in 'still waiting for' 'acquired ShareLock' 'lock timeout' 'deadlock detected' \
      'statement timeout' 'idle-in-transaction timeout' 'too many connections for role' 'duration: '; do
    echo "| $pattern | $(grep -c "$pattern" "$out_dir/postgres.log" || true) |"
  done
} | tee "$out_dir/log-summary.md"

echo
echo "=== Метрики Prometheus ==="
for query in \
  'pg_stat_database_deadlocks{datname="access_test"}' \
  'pg_stat_activity_count{datname="access_test",state="active"}' \
  'sum by (mode) (pg_locks_count{datname="access_test"})' \
  'pg_roles_connection_limit{rolname="chat_app"}'; do
  "${compose[@]}" exec -T prometheus wget -qO- \
    "http://127.0.0.1:9090/api/v1/query?query=$(printf '%s' "$query" | jq -sRr @uri)" \
    | jq -c --arg q "$query" '{query: $q, result: [.data.result[] | {metric: .metric, value: .value[1]}]}' \
    | tee -a "$out_dir/prometheus.jsonl" || true
done

echo
if (( failures > 0 )); then
  echo "FAIL: проверок не пройдено: $failures"
  exit 1
fi

echo "PASS: все симптомы воспроизведены, ограничены настройками и видны в логах"
