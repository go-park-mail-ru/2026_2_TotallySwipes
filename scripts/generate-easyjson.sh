#!/usr/bin/env bash
set -euo pipefail

repo_dir=$(cd "$(dirname "$0")/.." && pwd)
generator=github.com/mailru/easyjson/easyjson@v0.9.0

# Генератор отражает типы стандартной библиотеки, поэтому версия Go должна совпадать с CI.
export GOTOOLCHAIN="go$(awk '$1 == "go" { print $2; exit }' "$repo_dir/go.mod")"
export GOEXPERIMENT=""

cd "$repo_dir/services/gateway/internal/httpresponse"
go run "$generator" response.go

cd "$repo_dir/services/gateway/internal/handler/dto"
for source in *.go; do
    case "$source" in
        *_easyjson.go|*_test.go) continue ;;
    esac

    if ! grep -q '^//easyjson:json' "$source"; then
        continue
    fi

    case "$source" in
        chat.go|payment_webhook.go) go run "$generator" "$source" ;;
        *) go run "$generator" -disallow_unknown_fields "$source" ;;
    esac
done
