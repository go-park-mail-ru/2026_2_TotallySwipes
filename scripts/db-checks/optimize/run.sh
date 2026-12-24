#!/usr/bin/env bash
# Нагрузочный тест ленты, мэтчей и чатов до и после оптимизации.
#
#   bash scripts/db-checks/optimize/run.sh [STAY_ALIVE]
#
# 1. Поднимает отдельный PostgreSQL, применяет миграции без оптимизационных и заполняет БД (seed.sql).
# 2. «До»: EXPLAIN (ANALYZE, BUFFERS) для выбранных пользователей, pgbench, pg_stat_statements,
#    счётчики сканирований таблиц, медленные запросы из лога.
# 3. Применяет миграции оптимизации, переключает ленту на новые запросы.
# 4. «После»: то же самое на тех же данных. Итог — summary.md.
#
# Переменные: OPT_USERS (100000), PGBENCH_DURATION (30), PGBENCH_CLIENTS ("1 10").
set -euo pipefail

cd "$(dirname "$0")/../../.."
source scripts/db-checks/stand.sh

users="${OPT_USERS:-100000}"
duration="${PGBENCH_DURATION:-30}"
client_counts="${PGBENCH_CLIENTS:-1 10}"
optimization_migrations="000025_feed_match_indexes 000026_ssd_random_page_cost"
queries=scripts/db-checks/optimize/queries
stay_alive=0

if [[ $# -gt 1 || ( $# == 1 && "$1" != STAY_ALIVE ) ]]; then
  echo "Использование: bash scripts/db-checks/optimize/run.sh [STAY_ALIVE]"
  exit 1
fi

if [[ $# == 1 ]]; then
  stay_alive=1
fi

initialize_stand optimize "$stay_alive"
compose+=(-f scripts/db-checks/optimize/compose.override.yml)
out_dir="$(dirname "$log_file")"
today="$(date +%F)"

admin() {
  sql access_admin admin_test_only "$@"
}

is_optimization() {
  local name
  name="$(basename "$1" .up.sql)"
  [[ " $optimization_migrations " == *" $name "* ]]
}

prepare_database() {
  "${compose[@]}" up -d --wait --wait-timeout 180 postgres

  for migration in db/migrations/*.up.sql; do
    if is_optimization "$migration"; then
      echo "Пропуск до замера «после»: $migration"
      continue
    fi
    admin -q < "$migration" > /dev/null
  done

  admin -q < db/security/roles.sql
  admin -q < db/security/grants.sql
  admin -q <<'SQL'
ALTER ROLE auth_app PASSWORD 'auth_app_test_only';
ALTER ROLE profile_app PASSWORD 'profile_app_test_only';
ALTER ROLE matching_app PASSWORD 'matching_app_test_only';
ALTER ROLE chat_app PASSWORD 'chat_app_test_only';
ALTER ROLE onlineconf_app PASSWORD 'onlineconf_app_test_only';
ALTER ROLE monitor PASSWORD 'monitor_test_only';
CREATE EXTENSION IF NOT EXISTS pg_stat_statements;
SQL

  echo "Генерация данных: $users пользователей"
  admin -v users="$users" < scripts/db-checks/optimize/seed.sql | tee "$out_dir/seed.txt"

  # Ленту сервис отдаёт только пользователю с заполненной анкетой, фото, фильтром и городом
  # (ProfileService.feedViewer). Список таких зрителей нужен pgbench, чтобы выбирать их случайно.
  admin -q <<'SQL'
CREATE TABLE public.optimize_feed_viewer (n integer PRIMARY KEY, user_id bigint NOT NULL);
INSERT INTO public.optimize_feed_viewer
SELECT row_number() OVER (ORDER BY u.id), u.id
FROM public."user" AS u
JOIN public.profile AS p ON p.user_id = u.id
JOIN public.user_location AS l ON l.user_id = u.id
JOIN public.search_filter AS f ON f.user_id = u.id
JOIN LATERAL (
  SELECT * FROM public.profile_version WHERE profile_id = p.id ORDER BY revision DESC LIMIT 1
) AS v ON true
WHERE NOT u.is_disabled
  AND v.name IS NOT NULL AND v.birth_date IS NOT NULL AND v.sex IS NOT NULL AND v.dating_goal IS NOT NULL
  AND EXISTS (SELECT 1 FROM public.photo WHERE profile_id = p.id);
GRANT SELECT ON public.optimize_feed_viewer TO profile_app;
ANALYZE public.optimize_feed_viewer;
SQL
  feed_viewers=$(admin -Atc "SELECT count(*) FROM public.optimize_feed_viewer")
  echo "Зрителей, которым доступна лента: $feed_viewers"
}

# Пользователи для EXPLAIN: житель крупного и маленького города с заполненной анкетой,
# пользователь с наибольшим числом мэтчей и с наибольшим числом чатов.
pick_users() {
  local candidate="
    SELECT l.user_id FROM public.user_location AS l
    JOIN public.optimize_feed_viewer USING (user_id)
    WHERE lower(btrim(l.city)) = '%s' ORDER BY l.user_id LIMIT 1"
  # shellcheck disable=SC2059
  big_city_user=$(admin -Atc "$(printf "$candidate" 'москва')")
  # shellcheck disable=SC2059
  small_city_user=$(admin -Atc "$(printf "$candidate" 'магадан')")
  matches_user=$(admin -Atc "
    SELECT user_id FROM (SELECT first_user_id AS user_id FROM public.\"match\"
                         UNION ALL SELECT second_user_id FROM public.\"match\") AS m
    GROUP BY user_id ORDER BY count(*) DESC, user_id LIMIT 1")
  chats_user=$(admin -Atc "
    SELECT user_id FROM public.chat_member GROUP BY user_id ORDER BY count(*) DESC, user_id LIMIT 1")
  echo "EXPLAIN: Москва $big_city_user, Магадан $small_city_user, мэтчи $matches_user, чаты $chats_user" \
    | tee "$out_dir/explain-users.txt"
}

query() {
  # Текст запроса без строки-комментария об источнике.
  sed '/^--/d' "$queries/$1.sql"
}

explain() {
  local file="$1" name="$2" viewer="$3" lim
  case "$name" in
    feed-*) lim=11 ;;
    matches-*) lim=13 ;;
    chats-*) lim=101 ;;
  esac
  {
    echo "\\set viewer $viewer"
    echo "\\set cursor 0"
    echo "\\set lim $lim"
    echo "\\set before_id 9223372036854775807"
    echo "\\set off 0"
    echo "\\set today '''$today'''"
    echo "EXPLAIN (ANALYZE, BUFFERS)"
    query "$name"
    echo ";"
  } | admin -P pager=off >> "$file"
}

pgbench_script() {
  local scenario="$1" feed_suffix="$2"

  case "$scenario" in
    feed)
      # Как ProfileRepo.GetCandidatesByCursorAndLimit при limit = MaxFeedLimit (10):
      # свой город, затем другие города до limit + 1.
      cat <<EOF
\\set n random(1, :viewers)
SELECT user_id AS viewer FROM optimize_feed_viewer WHERE n = :n \\gset
\\set cursor 0
\\set lim 11
BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
SELECT count(*) AS same_city FROM (
$(query "feed-same$feed_suffix")
) AS batch \\gset
\\if :same_city < 11
\\set lim 11 - :same_city
SELECT count(*) AS other_cities FROM (
$(query "feed-other$feed_suffix")
) AS batch \\gset
\\endif
END;
EOF
      ;;
    matches)
      # Первая страница: MatchesDefaultLimit (12) + 1.
      cat <<EOF
\\set viewer random(1, :users)
\\set before_id 9223372036854775807
\\set lim 13
$(query matches-summary);
$(query matches-page);
EOF
      ;;
    chats)
      # Первая страница: defaultChatsLimit (100) + 1.
      cat <<EOF
\\set viewer random(1, :users)
\\set lim 101
\\set off 0
$(query chats-summary);
$(query chats-list);
EOF
      ;;
  esac
}

role_for() {
  case "$1" in
    feed) echo profile_app ;;
    matches) echo matching_app ;;
    chats) echo chat_app ;;
  esac
}

run_pgbench() {
  local phase="$1" scenario="$2" clients="$3" feed_suffix="$4"
  local role result
  role="$(role_for "$scenario")"
  result="$out_dir/$phase/pgbench-$scenario-$clients.log"

  "${compose[@]}" exec -T postgres sh -c 'rm -f /tmp/pgbench-tx*'
  pgbench_script "$scenario" "$feed_suffix" > "$out_dir/$phase/$scenario.pgbench"

  echo "pgbench $phase/$scenario: $clients клиентов, ${duration} с"
  "${compose[@]}" exec -T -e "PGPASSWORD=${role}_test_only" -e "PGAPPNAME=optimize-$phase-$scenario" postgres \
    pgbench -h 127.0.0.1 -U "$role" --no-vacuum --protocol=prepared \
    --client="$clients" --jobs="$clients" --time="$duration" --random-seed=42 \
    -D users="$users" -D viewers="$feed_viewers" -D today="$today" \
    --log --log-prefix=/tmp/pgbench-tx \
    --file=/dev/stdin access_test < "$out_dir/$phase/$scenario.pgbench" > "$result" 2>&1

  # Перцентили задержки по журналу транзакций pgbench (третье поле — микросекунды).
  "${compose[@]}" exec -T postgres sh -c 'cat /tmp/pgbench-tx*' \
    | awk '{print $3}' | sort -n \
    | awk '{v[NR]=$1} END {
        printf "p50_ms=%.3f p95_ms=%.3f p99_ms=%.3f\n", v[int(NR*0.50)]/1000, v[int(NR*0.95)]/1000, v[int(NR*0.99)]/1000
      }' >> "$result"

  grep -E '^(tps|latency average|number of failed)|^p50' "$result"
}

snapshot() {
  local phase="$1"
  admin -P pager=off > "$out_dir/$phase/stats.txt" <<'SQL'
\echo 'Запросы по суммарному времени (pg_stat_statements)'
SELECT r.rolname AS role, s.calls,
       round(s.mean_exec_time::numeric, 3) AS mean_ms,
       round(s.total_exec_time::numeric, 0) AS total_ms,
       round((s.shared_blks_hit + s.shared_blks_read)::numeric / nullif(s.calls, 0), 0) AS blocks_per_call,
       left(regexp_replace(s.query, '\s+', ' ', 'g'), 100) AS query
FROM pg_stat_statements AS s
JOIN pg_roles AS r ON r.oid = s.userid
WHERE r.rolname IN ('profile_app', 'matching_app', 'chat_app')
  AND s.query !~* '^\s*(begin|end)'
ORDER BY s.total_exec_time DESC
LIMIT 10;

\echo 'Сканирования таблиц'
SELECT relname, seq_scan, seq_tup_read, idx_scan, idx_tup_fetch
FROM pg_stat_user_tables
WHERE relname IN ('user_location', 'search_filter', 'swipe', 'match', 'profile',
                  'profile_version', 'chat_member', 'message')
ORDER BY relname;

\echo 'База'
SELECT xact_commit, xact_rollback, blks_read, blks_hit,
       round(100.0 * blks_hit / nullif(blks_hit + blks_read, 0), 2) AS cache_hit_pct,
       temp_files, deadlocks
FROM pg_stat_database
WHERE datname = current_database();
SQL
  cat "$out_dir/$phase/stats.txt"
}

run_phase() {
  local phase="$1" feed_suffix="$2"
  mkdir -p "$out_dir/$phase"
  echo
  echo "=== Замер: $phase ==="

  admin -q -c "DO \$\$ BEGIN RAISE LOG 'optimize phase start: $phase'; END \$\$;"
  admin -q -At -c "SELECT pg_stat_statements_reset();" -c "SELECT pg_stat_reset();" > /dev/null

  local file="$out_dir/$phase/explain.txt"
  : > "$file"
  for case in "feed-same$feed_suffix:$big_city_user:лента, свой город, Москва" \
              "feed-same$feed_suffix:$small_city_user:лента, свой город, Магадан" \
              "feed-other$feed_suffix:$big_city_user:лента, другие города" \
              "matches-summary:$matches_user:мэтчи, сводка" \
              "matches-page:$matches_user:мэтчи, страница" \
              "chats-summary:$chats_user:чаты, сводка" \
              "chats-list:$chats_user:чаты, список"; do
    IFS=: read -r name viewer title <<< "$case"
    echo "### $title ($name, пользователь $viewer)" >> "$file"
    explain "$file" "$name" "$viewer"
  done
  grep -E '^###|Execution Time' "$file"

  for scenario in feed matches chats; do
    for clients in $client_counts; do
      run_pgbench "$phase" "$scenario" "$clients" "$feed_suffix"
    done
  done

  snapshot "$phase"
}

summary() {
  local file="$out_dir/summary.md"
  {
    echo "| Сценарий | Клиенты | TPS до | TPS после | Средняя, мс до | после | p95, мс до | после | p99, мс до | после | Ошибки до/после |"
    echo "|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|"
    for scenario in feed matches chats; do
      for clients in $client_counts; do
        local b="$out_dir/before/pgbench-$scenario-$clients.log" a="$out_dir/after/pgbench-$scenario-$clients.log"
        field() { grep -m1 "$2" "$1" | sed -E "$3"; }
        printf '| %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s/%s |\n' "$scenario" "$clients" \
          "$(field "$b" '^tps' 's/tps = ([0-9]+).*/\1/')" "$(field "$a" '^tps' 's/tps = ([0-9]+).*/\1/')" \
          "$(field "$b" 'latency average' 's/.*= ([0-9.]+) ms/\1/')" "$(field "$a" 'latency average' 's/.*= ([0-9.]+) ms/\1/')" \
          "$(field "$b" '^p50' 's/.*p95_ms=([0-9.]+).*/\1/')" "$(field "$a" '^p50' 's/.*p95_ms=([0-9.]+).*/\1/')" \
          "$(field "$b" '^p50' 's/.*p99_ms=([0-9.]+).*/\1/')" "$(field "$a" '^p50' 's/.*p99_ms=([0-9.]+).*/\1/')" \
          "$(field "$b" 'number of failed' 's/.*: ([0-9]+).*/\1/')" "$(field "$a" 'number of failed' 's/.*: ([0-9]+).*/\1/')"
      done
    done
  } > "$file"

  # Медленные запросы сервисов (> 50 мс) из лога PostgreSQL по фазам.
  "${compose[@]}" logs --no-color postgres > "$out_dir/postgres.log" 2>&1
  {
    echo
    echo "| Медленных запросов (> 50 мс) | до | после |"
    echo "|---|---:|---:|"
    for role in profile_app matching_app chat_app; do
      printf '| %s | %s | %s |\n' "$role" \
        "$(awk '/optimize phase start: before/{p=1} /optimize phase start: after/{p=0} p' "$out_dir/postgres.log" | grep -c "user=$role .*duration:" || true)" \
        "$(awk '/optimize phase start: after/{p=1} p' "$out_dir/postgres.log" | grep -c "user=$role .*duration:" || true)"
    done
  } >> "$file"

  echo
  cat "$file"
}

prepare_database
pick_users

if [[ "$stay_alive" == 1 ]]; then
  start_monitoring
fi

run_phase before ".before"

echo
echo "=== Оптимизация ==="
for name in $optimization_migrations; do
  echo "Миграция: $name"
  admin < "db/migrations/$name.up.sql"
done
admin -q -c "ANALYZE public.user_location; ANALYZE public.swipe; ANALYZE public.\"match\";"

run_phase after ""
summary

echo "PASS: прогон оптимизации завершён"
