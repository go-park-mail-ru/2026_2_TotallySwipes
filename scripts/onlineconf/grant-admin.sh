#!/usr/bin/env bash
# Делает пользователя админом OnlineConf: scripts/onlineconf/grant-admin.sh admin@example.com
set -euo pipefail

if [[ $# -ne 1 || -z "$1" ]]; then
  echo "usage: $0 <email>" >&2
  exit 1
fi

repository_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
compose_file="${COMPOSE_FILE:-$repository_dir/docker-compose.microservices.yml}"
project="${COMPOSE_PROJECT:-${PROJECT:-totallyswipes-microservices}}"

docker compose -f "$compose_file" -p "$project" exec -T postgres \
  sh -ec 'exec psql -X -U "$POSTGRES_USER" -d "$POSTGRES_DB" -v ON_ERROR_STOP=1 -v email="$1"' sh "$1" <<'SQL'
BEGIN;
SELECT COALESCE((SELECT id FROM public."user" WHERE lower(email) = lower(btrim(:'email'))), 0) AS admin_user_id,
       EXISTS (SELECT 1 FROM public."user" WHERE lower(email) = lower(btrim(:'email'))) AS admin_found \gset
\if :admin_found
WITH ins AS (
    INSERT INTO onlineconf.admin (user_id, granted_by) VALUES (:admin_user_id, NULL)
    ON CONFLICT DO NOTHING
    RETURNING user_id
)
INSERT INTO onlineconf.history (action, after, actor_id)
SELECT 'admin_add', jsonb_build_object('user_id', user_id, 'email', :'email', 'source', 'grant-admin.sh'), user_id FROM ins;
\echo 'OnlineConf: доступ к админке выдан'
\else
\echo 'OnlineConf: пользователь с таким email не найден'
\endif
COMMIT;
SQL
