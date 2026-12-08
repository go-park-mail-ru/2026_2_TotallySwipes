# Конфигурация микросервисов

Деплой из GitHub Actions описан в [production.md](production.md).
Для ручного запуска и CI/CD используется один `docker-compose.yml`.

Имя проекта, сети и volumes: `totallyswipes-microservices`.

## Env-файлы

Шаблон настроек лежит рядом с тем, что он настраивает: у сервисов —
`services/<name>/.env.example`, у инфраструктуры — `deploy/postgres/`, `deploy/minio/`,
`deploy/monitoring/grafana/`. Локальные копии `.env` исключены из Git и Docker build context. На другом компьютере
создать их из шаблонов:

```bash
for template in services/*/.env.example deploy/*/.env.example deploy/monitoring/grafana/.env.example; do
  target="${template%.example}"
  if [ ! -e "$target" ]; then
    cp "$template" "$target"
    chmod 600 "$target"
  fi
done
```

Заменить значения `replace-*` перед использованием. Реальные секреты не коммитить.

- `deploy/postgres/.env` — администратор БД и подключение мигратора.
- `services/gateway/.env` — HTTP, JWT-проверка, адреса gRPC, настройки WebSocket.
- `services/auth/.env` — роль `auth_app`, Redis, выпуск JWT.
- `services/profile/.env` — роль `profile_app`, Redis, геокодер, фотографии.
- `services/matching/.env` — роль `matching_app`, Redis, Profile, Chat и Timepad.
- `services/chat/.env` — роль `chat_app`, Profile и медиа.
- `deploy/minio/.env` — административная учётная запись MinIO.
- `deploy/monitoring/grafana/.env` — логин, пароль и публичный URL Grafana.

## Трассировка HTTP и gRPC

`pkg/telemetry` создаёт провайдеры метрик и трейсов. Gateway, Auth, Profile,
Matching, Chat и OnlineConf подключают их до создания gRPC-клиентов.
Входящие HTTP-запросы Gateway и входящие/исходящие gRPC-вызовы создают спаны,
связанные через W3C `traceparent`. Передача `request_id` продолжает работать отдельно.

Для отправки трейсов в каждом `services/<name>/.env` задать адрес доступного
OTLP/gRPC-приёмника, например Tempo:

```dotenv
OTEL_EXPORTER_OTLP_ENDPOINT=http://tempo:4317
OTEL_TRACES_SAMPLER=parentbased_traceidratio
OTEL_TRACES_SAMPLER_ARG=1
```

`1` записывает все корневые трейсы, `0.1` — примерно 10%; дочерние спаны
наследуют решение родителя. Можно использовать стандартный
`OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` вместо общего endpoint.
При пустых обоих endpoint в окружении процесса трассировка выключена, метрики продолжают работать.
Compose по умолчанию устанавливает `OTEL_EXPORTER_OTLP_ENDPOINT=http://tempo:4317`
для всех шести сервисов, в том числе если в старых `*_ENV` секретах endpoint пустой.
Для другого общего адреса задать `OTEL_EXPORTER_OTLP_ENDPOINT` в окружении команды Compose.
Для выключения экспорта через Compose явно задать эту переменную пустой и не указывать
`OTEL_EXPORTER_OTLP_TRACES_ENDPOINT`.
Эти переменные читает OpenTelemetry из окружения процесса, отдельные поля
в конфигурациях сервисов не нужны. При деплое через Actions обновить
соответствующие `*_ENV` секреты полными env-файлами.

При остановке сервера `Telemetry.Shutdown` отправляет накопленные спаны
в пределах `SHUTDOWN_TIMEOUT`. Имя сервиса задаётся точкой входа через `service.name`.
Названия HTTP-спанов используют шаблоны маршрутов без конкретных ID.
Для gRPC-стримов span завершается после закрытия RPC; для WebSocket HTTP-span
живёт до выхода из обработчика. Отдельных спанов команд и событий WebSocket пока нет.

Tempo запускается в профиле `monitoring` и принимает OTLP/gRPC на `tempo:4317`.
Внешние порты Tempo не публикуются: сервисы обращаются к нему через сети `data`
и `edge`, Grafana читает трейсы по `http://tempo:3200`. Конфигурация находится
в `deploy/monitoring/tempo.yml`. WAL и блоки хранятся в постоянном volume
`microservices_tempo`; срок хранения блоков — 24 часа.

Источник данных `Tempo` (UID `tempo`) добавляется автоматически через provisioning.
После деплоя откройте Grafana → Explore → Tempo, выберите время и выполните поиск
по сервису. Пример TraceQL: `{ resource.service.name = "gateway" }`.
Откройте найденный trace: в нём будут видны вложенные HTTP/gRPC-спаны сервисов.
Metrics-generator Tempo не включён: существующие графики запросов продолжают
использовать Prometheus. Prometheus также опрашивает служебные метрики Tempo.

Для ручного запуска инфраструктуры трассировки:

```bash
docker compose -p totallyswipes-microservices --profile monitoring up -d tempo prometheus grafana
```

Сервисы нужно пересоздать после подключения настроек экспорта. В GitHub Actions
это выполняется обычным деплоем: Tempo поднимается в постоянном проекте до запуска
нового релиза приложений. При локальном запуске всего проекта используйте профиль
`monitoring` вместе с `edge`, чтобы приёмник трейсов был доступен:

```bash
docker compose --profile edge --profile monitoring up -d --build
```

Volume Grafana и пользовательские дашборды при этом сохраняются. Дополнительный
GitHub secret для Tempo не нужен: конфигурация не содержит учётных данных.
Инструментирование SQL, Redis, MinIO и внешних HTTP-клиентов добавляется отдельно.
У OnlineConf подключены трейсы входящих RPC; его HTTP `/metrics` остаётся
отдельной незавершённой задачей.

## Мониторинг

Grafana запускается деплоем в постоянном проекте `totallyswipes-microservices`,
сохраняет данные в volume `microservices_grafana` и доступна nginx в сети
`totallyswipes-edge` по адресу `http://grafana:3000`. Порт на сервер не публикуется.
Для ручного запуска:

```bash
docker compose -f docker-compose.yml --profile monitoring up -d node_exporter prometheus tempo grafana
```

В GitHub Actions секрет `GRAFANA_ENV` должен содержать весь `deploy/monitoring/grafana/.env`.
Параметры `GF_SECURITY_ADMIN_USER` и `GF_SECURITY_ADMIN_PASSWORD` создают администратора
при первом запуске с пустым хранилищем. Для существующей учётной записи пароль
меняется в Grafana, а не повторным изменением env.

Публичный адрес — `https://totally-swipes.ru/admin/monitoring/`. Для него нужно отдельно
добавить маршрут nginx с проксированием на `http://grafana:3000`, сохраняя префикс
`/admin/monitoring/`, поскольку включён `GF_SERVER_SERVE_FROM_SUB_PATH`.
Вход выполняется через собственную форму Grafana; JWT основного приложения не используется.
Источник данных Prometheus подключается автоматически из
`deploy/monitoring/grafana/provisioning/datasources/prometheus.yml`.
Prometheus опрашивает Gateway, Auth, Profile, Matching и Chat каждые 15 секунд
и хранит метрики 15 дней в отдельном volume. Он подключён к сетям `data` и `edge`,
чтобы обращаться к сервисам по их DNS-именам. OnlineConf пока не опрашивается.
При переключении релиза в общих сетях временно присутствуют обе версии сервисов;
статические targets не гарантируют сбор метрик с каждой из них до остановки старой версии.
Порты Prometheus и Grafana наружу не публикуются.

Дашборд `Totally-swipes-auto` загружается автоматически в папку
`Totally Swipes — Автоматические`. Он показывает HTTP/RPC-запросы, ошибки,
задержки p50/p95/p99, CPU, память и диск машины. Вверху доступны фильтры
`Сервис` (All или один/несколько сервисов), `HTTP-маршрут`, `RPC-метод`, `Машина`.
Ресурсы машины не зависят от выбранного сервиса. OnlineConf появится после
подключения его метрик и добавления target в Prometheus.

JSON находится в `deploy/monitoring/grafana/dashboards/totally-swipes-auto.json`.
У него отдельные UID и provider, поэтому существующие пользовательские дашборды
не заменяются. Volume с базой Grafana сохраняется. `disableDeletion: true`
запрещает удалять этот дашборд при исчезновении файла provisioning.
Автоматический дашборд изменяется через JSON; для собственных правок в UI
создайте его копию с другим UID.

После получения обновлений выполните из каталога релиза:

```bash
docker compose -p totallyswipes-microservices -f docker-compose.yml --profile monitoring up -d --no-deps grafana
```

Команда применит новое подключение JSON-файлов без удаления volume Grafana.
В штатном GitHub Actions деплое этот шаг уже выполняется скриптом деплоя.

node_exporter собирает CPU, память, размер и свободное место файловых систем,
а также дисковые операции всей Linux-машины. Prometheus читает
`node_exporter:9100/metrics` по внутренней сети `monitoring`; порт наружу не публикуется.
Для доступа к данным хоста подключены его корень в `/host` только для чтения
и пространство PID хоста. Docker socket не нужен.
Конфигурация рассчитана на Linux-сервер; на Docker Desktop метрики относятся к Linux VM.

В Grafana Explore выбрать Prometheus и проверить `up{job="node_exporter"}` — должно быть `1`.
Общая загрузка CPU машины, проценты:

```promql
100 * (1 - avg by (instance) (
  rate(node_cpu_seconds_total{job="node_exporter", mode="idle"}[5m])
))
```

Использованная оперативная память машины, проценты:

```promql
100 * (1 - node_memory_MemAvailable_bytes{job="node_exporter"}
  / node_memory_MemTotal_bytes{job="node_exporter"})
```

Занятое место корневой файловой системы, проценты (по доступному обычному пользователю месту):

```promql
100 * (1 - node_filesystem_avail_bytes{job="node_exporter", mountpoint="/", fstype!="rootfs"}
  / node_filesystem_size_bytes{job="node_exporter", mountpoint="/", fstype!="rootfs"})
```

Метрики отдельных Docker-контейнеров после замены cAdvisor не собираются.

`JWT_SECRET` в Auth и Gateway должен совпадать. Пароли в DATABASE_URL должны совпадать
с паролями соответствующих ролей PostgreSQL. Спецсимволы в паролях внутри URL кодируются.
Файлы env задаются через env_file; ссылки на контейнеры используют DNS-имена Compose,
например `postgres:5432`, а не localhost.

Redis пока запускается с постоянными параметрами из Compose. Конфигурация nginx находится
в `deploy/nginx/default.conf`; публичный домен — `totally-swipes.ru`.

## PostgreSQL: конфигурация и мониторинг

Настройки сервера находятся в `deploy/postgres/postgresql.conf`: лимит соединений,
логирование, `pg_stat_statements`. Обоснование значений —
[docs/db-administration.md](../docs/db-administration.md).

Деплой запускает postgres с `--no-recreate`, чтобы не перезапускать работающую БД.
Изменённый конфиг применяется после однократного пересоздания контейнера; данные
остаются в volume:

```bash
docker compose -p totallyswipes-microservices -f docker-compose.yml up -d --no-deps --force-recreate postgres
docker compose -p totallyswipes-microservices -f docker-compose.yml exec postgres \
  sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "SHOW config_file" -c "SHOW shared_preload_libraries"'
```

Пока конфигурация не применена, `deploy.sh` выводит предупреждение.

При каждом деплое по порядку применяются `db/security/roles.sql` (роли, лимиты, таймауты),
пароли из env, `db/security/grants.sql` и `db/security/monitoring.sql`.

`postgres_exporter` входит в профиль `monitoring` и подключается под ролью `monitor`
(строка подключения в `deploy/postgres-exporter/.env`). Prometheus собирает с него метрики
в job `postgres`. Дашборд «PostgreSQL — администрирование» подгружается автоматически.

Пул сервиса задаётся в его env: `DB_MAX_OPEN_CONNS`, `DB_MAX_IDLE_CONNS`,
`DB_CONN_MAX_LIFETIME`, `DB_CONN_MAX_IDLE_TIME`. При увеличении пула нужно увеличить
`CONNECTION LIMIT` роли в `roles.sql`: во время переключения релиза работают две версии сервиса.

## Подготовка инфраструктуры

```bash
docker compose -f docker-compose.yml up -d postgres redis minio
docker compose -f docker-compose.yml run --rm migrate
```

На новой БД создать роли, затем выдать права:

```bash
docker compose -f docker-compose.yml exec -T postgres \
  sh -c 'exec psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -v ON_ERROR_STOP=1' \
  < db/security/roles.sql

docker compose -f docker-compose.yml exec -T postgres \
  sh -c 'exec psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -v ON_ERROR_STOP=1' \
  < db/security/grants.sql
```

`roles.sql` создаёт отсутствующие роли и допускает повторный запуск.
`grants.sql` можно применять повторно после новых миграций.

Далее войти администратором через psql и задать пароли через `\password auth_app`,
`\password profile_app`, `\password matching_app`, `\password chat_app`, `\password monitor`.
При ручном запуске Compose env-файлы сами пользователей БД не создают.
При деплое через GitHub Actions скрипт создаёт роли, устанавливает пароли
четырёх сервисов из их `DATABASE_URL` и выдаёт права автоматически.

Пользователи MinIO `profile_storage` и `chat_storage` также должны быть созданы отдельно
с доступом к своим bucket: `photos` и `chat-media`. Значения в env — предложенный контракт;
автоматическая подготовка пользователей и политик MinIO в этот Compose пока не включена.

## Запуск приложений

У каждого сервиса свой `services/<name>/Dockerfile`; собирается из корня репозитория.
Перед запуском Gateway создать общую сеть с фронтендом, как описано ниже.

```bash
docker compose -f docker-compose.yml up -d --build auth profile matching chat gateway
```

Точки входа Auth, Profile, Matching, Chat и Gateway подключены. Проверка сборки
и nginx не заменяет сквозную проверку всего приложения.
Готовность приложений проверяется через gRPC Health Check и HTTP `/health` Gateway.

`GRPC_REQUEST_TIMEOUT` ограничивает длительность обычных RPC Gateway, включая команды
из WebSocket. Для Chat этот параметр также задаёт таймаут вызова Auth при рассмотрении
жалобы с блокировкой аккаунта (по умолчанию 5 секунд). Адрес задаётся через
`AUTH_GRPC_ADDR`, Compose подставляет адрес Auth текущего релиза. Для блокировки
нужны права из миграции `000018_auth_account_block`.

При создании жалобы `POST /api/v1/report` обязательно поле `reason` из списка в OpenAPI.
Рассмотрение выполняется через `POST /api/v1/admin/reports/{id}/review`.
Блокировка запрещает login и refresh и отзывает все сессии пользователя в Redis.
На каждом защищённом запросе Gateway вызывает Auth.CheckAccess: проверяет блокировку
в PostgreSQL и действительность сессии в Redis. Заблокированный аккаунт получает
`403 ACCOUNT_BLOCKED`, отозванная сессия — `401 SESSION_REVOKED`. При недоступности
проверки возвращается `503 AUTH_UNAVAILABLE`. Новые поля JWT не требуются.
WebSocket проверяет доступ перед каждой командой и каждые 5 секунд простоя
(плюс время RPC). При блокировке соединение закрывается с кодом `1008 ACCOUNT_BLOCKED`.
Разблокировка аккаунта не реализована.

Подписка
`SubscribeEvents` живёт до закрытия соединения и этим таймаутом
не ограничивается. Более короткий дедлайн входящего контекста сохраняется.

При SIGINT/SIGTERM Gateway перестаёт принимать запросы, отправляет открытым WebSocket
код закрытия 1001, отменяет их подписки и ждёт завершения циклов. Обычные HTTP-запросы
могут завершиться в пределах `SHUTDOWN_TIMEOUT`; после его истечения соединения
закрываются принудительно. Затем закрываются gRPC-клиенты. В Compose для Gateway
задан `stop_grace_period: 30s`, больше стандартного `SHUTDOWN_TIMEOUT=10s`.
При увеличении `SHUTDOWN_TIMEOUT` нужно также увеличить `stop_grace_period`.

- `profile` — анкета, фото (загрузка, удаление, порядок, отдача файла для `/media/...`),
  психологический тест, фильтр поиска, геолокация и внутренние RPC для matching/chat:
  `SearchCandidates`, `GetProfilesBatch`, `GetProfileChatSummaries`.
- `auth` — регистрация, вход, refresh и logout. Список незаполненных полей анкеты при входе
  запрашивает у `profile` по gRPC, поэтому стартует после него.

Общий слой gRPC (у Auth и Profile — свои копии в `services/<name>/internal/`):

- `grpcserver` — интерсепторы (recovery, request ID из метаданных `x-request-id`,
  логирование, перевод ошибок), health-сервис, reflection и graceful shutdown по `SHUTDOWN_TIMEOUT`;
- `grpcclient` — клиентское соединение: проброс request ID, таймаут `GRPC_REQUEST_TIMEOUT`,
  восстановление доменных ошибок;
- `grpcerr` — реестр доменных ошибок сервиса (`model.Err*`) ↔ gRPC-код и `ErrorInfo.reason`.
  По `reason` Gateway восстанавливает доменную ошибку и отвечает нужным HTTP-кодом.
  Новую доменную ошибку нужно добавить в реестр, иначе клиент получит `Internal`.

В Gateway общий gRPC-интерсептор пробрасывает request ID и восстанавливает ошибки
Auth/Profile; отдельный UnaryTimeoutInterceptor ограничивает длительность каждого RPC.
Лимит сообщений для Profile соответствует максимальному размеру фото с запасом, у Auth — стандартный (4 МиБ),
для отправки медиа в Chat — 12 МиБ. Health-сервисы есть у всех gRPC-сервисов,
reflection подключён у Auth/Profile.

## Nginx и сеть

Nginx находится в профиле `edge`, поэтому по умолчанию не запускается. Он завершает TLS
и направляет запросы:

- `https://totally-swipes.ru/api/...` — HTTP API Gateway;
- `https://totally-swipes.ru/media/...` — фотографии через Gateway;
- `wss://totally-swipes.ru/ws` — WebSocket Gateway;
- остальные пути — HTTP-сервер фронтенда `frontend:80`.

В `proxy_pass` для Gateway нет завершающего `/`: исходный путь запроса сохраняется.
`proxy_read_timeout 90s` у WebSocket ограничивает паузу между чтениями от Gateway,
а не полную длительность соединения. Gateway отправляет ping каждые 25 секунд.

На сервере должны быть DNS-запись домена на IP этой машины, открытые входящие порты
80/443 и действующий сертификат именно для `totally-swipes.ru`. Compose подключает
`certs/fullchain.pem` и `certs/privkey.pem` в nginx; эти файлы не коммитятся.
После обновления сертификата выполнить перезагрузку конфигурации nginx.

Фронтенд и бэкенд запускаются разными Compose-проектами. Один раз создать общую сеть:

```bash
docker network create totallyswipes-edge
docker network create --internal totallyswipes-data
```

Бэкенд уже подключает Gateway и nginx к этой внешней сети. В Compose фронтенда добавить
следующий фрагмент к существующему сервису, сохранив его остальные параметры и сети:

```yaml
services:
  frontend:
    networks:
      default:
      edge:
        aliases:
          - frontend

networks:
  default:
  edge:
    name: totallyswipes-edge
    external: true
```

Здесь принято, что HTTP-сервер фронтенда слушает порт 80 внутри контейнера. Если порт
другой, изменить `server frontend:80 resolve` в nginx. Переходы по URL SPA должен
обрабатывать HTTP-сервер фронтенда (например, через `try_files ... /index.html`).
Только внешний nginx публикует порты 80/443 хоста: публикацию этих портов у фронтенда
нужно убрать. `localhost` внутри nginx указывает на сам контейнер nginx.

В локальном `services/gateway/.env` задать:

```dotenv
CORS_ORIGINS=https://totally-swipes.ru
WS_ALLOWED_ORIGINS=https://totally-swipes.ru
COOKIE_SECURE=true
TLS_CERT_FILE=
TLS_KEY_FILE=
```

Origin — адрес страницы браузера с протоколом HTTPS, без пути и завершающего `/`.
Это не `wss://totally-swipes.ru/ws`. Nginx передаёт исходный Origin в Gateway;
проверки CORS и WebSocket Origin выполняются в Gateway. При одном домене фронтенда
и API дополнительные CORS-заголовки от nginx не нужны. В прежнем шаблоне был домен
`totally-swipes.ru` с дефисом; локальные env-файлы нужно обновить под выбранный домен.

Gateway работает без собственного TLS. Cookie Secure включён в расчёте на внешний HTTPS;
для локального HTTP его потребуется отключить.

После подготовки сертификатов и запуска фронтенда и Gateway проверить и запустить nginx:

```bash
docker compose -f docker-compose.yml --profile edge run --rm --no-deps nginx nginx -t
docker compose -f docker-compose.yml --profile edge up -d nginx
```

Перезагрузка после изменения конфигурации или сертификата:

```bash
docker compose -f docker-compose.yml --profile edge exec nginx nginx -t
docker compose -f docker-compose.yml --profile edge exec nginx nginx -s reload
```

Сети:

- `edge` (`totallyswipes-edge`) — Nginx, Gateway и фронтенд из отдельного Compose;
- `backend` — Gateway и микросервисы, с исходящим доступом к внешним API;
- `data` (`totallyswipes-data`) — сервисы и хранилища, общая внутренняя сеть Docker.

Gateway не подключён к data-сети. PostgreSQL, Redis, MinIO и gRPC-порты не публикуются
на хост. Только Nginx публикует 80/443, когда включён его профиль.

Проверка конфигурации без запуска:

```bash
docker compose -f docker-compose.yml --profile edge --profile tools config --quiet
```
