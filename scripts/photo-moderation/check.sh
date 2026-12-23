#!/usr/bin/env bash
set -euo pipefail

repo_dir=$(cd "$(dirname "$0")/../.." && pwd)
endpoint=${PHOTO_MODERATOR_URL:-http://127.0.0.1:8090}
result_dir="$repo_dir/arifacts/photo-moderation/$(date +%Y%m%d-%H%M%S)"
mkdir -p "$result_dir"

for photo in girl.jpeg girl2.jpeg utka.webp; do
    printf '\nПроверяем: %s\n' "$photo"

    curl --silent --show-error --fail-with-body \
        --connect-timeout 5 --max-time 60 \
        --header 'Content-Type: application/octet-stream' \
        --data-binary "@$repo_dir/$photo" \
        --output "$result_dir/$photo.json" \
        --write-out 'HTTP %{http_code}; время: %{time_total} с\n' \
        "$endpoint/analyze"

    python3 -m json.tool "$result_dir/$photo.json"
done

printf '\nОтветы сохранены: %s\n' "$result_dir"
