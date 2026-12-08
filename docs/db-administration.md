# Администрирование PostgreSQL

Роли сервисов, права и первый нагрузочный тест описаны в [db-observations.md](db-observations.md)
(коммит `17902aa`). Здесь описаны конфигурация сервера, лимиты соединений, таймауты ролей,
мониторинг в production и проверка типовых проблем: блокировок, deadlock, долгих запросов,
незакрытых транзакций и исчерпания соединений.

Файлы:

- конфигурация сервера: [deploy/postgres/postgresql.conf](../deploy/postgres/postgresql.conf);
- роли, лимиты соединений и таймауты: [db/security/roles.sql](../db/security/roles.sql);
- права: [db/security/grants.sql](../db/security/grants.sql);
- `pg_stat_statements`: [db/security/monitoring.sql](../db/security/monitoring.sql);
- пул соединений сервисов: [pkg/dbpool](../pkg/dbpool/dbpool.go);
- exporter и дашборд: [docker-compose.yml](../docker-compose.yml),
  [postgres.json](../deploy/monitoring/grafana/dashboards/postgres.json);
- проверки: [scripts/db-checks](../scripts/db-checks/README.md);
- сохранённые результаты: [db-results](db-results).

## Роли и права

Каждый сервис подключается отдельной ролью. Gateway к БД не подключается.

| Роль | Сервис | Доступ |
|---|---|---|
| `auth_app` | Auth | `user`: вход, регистрация, блокировка; создание пустой анкеты |
| `profile_app` | Profile | анкеты, версии, фото, фильтры, геолокация; `tag` только чтение |
| `matching_app` | Matching | свайпы, мэтчи, блокировки пользователей; анкеты только чтение |
| `chat_app` | Chat | чаты, сообщения без UPDATE и DELETE, жалобы |
| `onlineconf_app` | OnlineConf | схема `onlineconf`; из `user` только `id`, `email` |
| `monitor` | postgres_exporter | `pg_monitor` и `monitoring.pg_stat_statements`; доступа к данным нет |

Права выданы на конкретные таблицы, где возможно — на столбцы: `password_hash` читает
только `auth_app`. Роли сервисов созданы с `NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION
NOBYPASSRLS` и не могут выполнять DDL. У `PUBLIC` отозваны `CONNECT` к базе и `CREATE`
в схеме `public`. Пароли хранятся в env сервисов и секретах GitHub и устанавливаются
`deploy.sh` при каждом деплое, хеши — `scram-sha-256`. PostgreSQL доступен только во
внутренней сети `data`, порт наружу не публикуется.

`pg_stat_statements` установлен в отдельную схему `monitoring`, `USAGE` на неё есть только у
`monitor`. Сервисы не видят тексты запросов других ролей.

При проверке логов обнаружено, что `log_statement = 'ddl'` записывал `ALTER ROLE ... PASSWORD`
вместе с паролем. Установка паролей в `deploy.sh` и на стенде теперь выполняется в
транзакции с `SET LOCAL log_statement = 'none'`; `check-access.sh` проверяет, что паролей
в логе нет.

## Соединения

Ранее пулы `database/sql` в сервисах не ограничивались: новое соединение открывалось на
каждый параллельный запрос. При всплеске нагрузки один сервис мог занять все
`max_connections`, после чего не подключились бы остальные сервисы и миграции.

Лимиты заданы на трёх уровнях:

| Уровень | Где задаётся | Значение |
|---|---|---|
| Пул сервиса | `DB_MAX_OPEN_CONNS`, [pkg/dbpool](../pkg/dbpool/dbpool.go) | 10, OnlineConf — 5 |
| Роль | `CONNECTION LIMIT` в `roles.sql` | 25, OnlineConf — 12, monitor — 3 |
| Сервер | `max_connections` / `superuser_reserved_connections` | 150 / 5 |

Лимит роли равен 2 × пул + запас: при переключении релиза старая и новая версии сервиса
работают одновременно. Сумма лимитов ролей — 115, что меньше 145 доступных обычным ролям,
поэтому администратор и миграции подключаются даже при исчерпании всех лимитов.
Соединения пула пересоздаются раз в 30 минут (`ConnMaxLifetime`), простаивающие
закрываются через 5 минут (`ConnMaxIdleTime`).

## Таймауты ролей

Заданы через `ALTER ROLE ... SET` и действуют на любое соединение роли без изменений в коде.

| Параметр | Значение | Назначение |
|---|---|---|
| `statement_timeout` | 5s | gRPC-запрос ограничен 5 с (`GRPC_REQUEST_TIMEOUT`), более долгий SQL-запрос не нужен клиенту |
| `lock_timeout` | 2s | долгая транзакция не собирает очередь запросов к той же строке, например к `chat_sequence` |
| `idle_in_transaction_session_timeout` | 15s | закрывает сессию, в которой транзакция не завершена Commit или Rollback |

Для `monitor`: `statement_timeout = 10s`, `lock_timeout = 1s`. Глобальный
`idle_in_transaction_session_timeout = 60s` действует для остальных ролей.

## Параметры сервера

| Параметр | Значение | Назначение |
|---|---|---|
| `max_connections` | 150 | бюджет соединений выше |
| `shared_buffers` / `effective_cache_size` | 256MB / 768MB | рабочий набор таблиц в кеше |
| `work_mem` | 8MB | 150 соединений × 8MB помещаются в RAM |
| `password_encryption` | scram-sha-256 | без MD5 |
| `tcp_keepalives_*` | 60s / 10s / 6 | соединения упавших контейнеров закрываются примерно за 2 минуты |
| `shared_preload_libraries` | pg_stat_statements | статистика запросов |
| `track_io_timing` | on | время чтения блоков в статистике |

## Метрики и логи

`postgres_exporter` входит в профиль `monitoring` и подключается ролью `monitor`.
Включены коллекторы `stat_statements` и `long_running_transactions`. Auth, Profile, Matching
и Chat публикуют на `/metrics` состояние пула (`go_sql_*`): открытые и занятые соединения,
лимит, число и время ожиданий свободного соединения.

Дашборд «PostgreSQL — администрирование» одинаков для production и стенда:

1. соединения ролей и их `CONNECTION LIMIT`, занятость `max_connections`, сессии по состоянию,
   самая долгая транзакция по сервису, транзакции дольше 5 минут;
2. commit/rollback, блокировки по режимам, deadlock;
3. топ-10 запросов `pg_stat_statements` по времени, вызовам и среднему времени, cache hit,
   временные файлы;
4. пулы сервисов и ожидание соединения.

Префикс строки лога: `время [pid] user=… db=… app=… client=…`. По `app=` из
`application_name` строка относится к сервису.

| Что логируется | Настройка |
|---|---|
| Запросы дольше 250 мс | `log_min_duration_statement = 250ms` |
| Ожидание блокировки дольше 1 с, deadlock | `log_lock_waits = on`, `deadlock_timeout = 1s` |
| Подключения и отключения | `log_connections`, `log_disconnections` |
| DDL | `log_statement = 'ddl'` |
| Временные файлы | `log_temp_files = 0` |
| Checkpoint, autovacuum дольше 1 с | `log_checkpoints`, `log_autovacuum_min_duration = 1s` |

## Запуск и условия

```bash
bash scripts/db-checks/check-access.sh
bash scripts/db-checks/symptoms.sh
PGBENCH_DURATION=60 PGBENCH_CLIENTS="1 5 10" bash scripts/db-checks/load.sh all
```

Каждый скрипт поднимает отдельный PostgreSQL с тем же `postgresql.conf` и `db/security/*.sql`,
что production, и удаляет его после сохранения логов. С `STAY_ALIVE` стенд остаётся запущенным,
дашборд — http://localhost:3000/d/postgres-basics.

Условия: 9 декабря 2026 года, Docker Desktop, 15 CPU, около 15,6 GiB памяти, образ
`postgis/postgis:16-3.6` с платформой `linux/amd64` на `aarch64`, данные в tmpfs.
Это локальный стенд; результаты не являются оценкой production.

## 1. Доступы и конфигурация

`check-access.sh`: 51 проверка, ошибок нет
([лог](db-results/totallyswipes-check-access-1796766003-46264/run.log)).
Подтверждены подключения ролей, отказ при неверном пароле, разрешённые запросы,
18 отказов с SQLSTATE 42501, загрузка `postgresql.conf` и `pg_stat_statements`,
таймауты всех ролей сервисов, сумма лимитов ролей и отсутствие паролей в логе.

## 2. Типовые проблемы

`symptoms.sh`: 18 проверок, ошибок нет
([артефакты](db-results/totallyswipes-symptoms-1796765915-45727)). Все сессии работают
под `chat_app`.

| Сценарий | Результат | Где видно |
|---|---|---|
| Транзакция держит строку `chat_sequence` 4 с, вторая обновляет ту же строку | вторая ждёт и через 2 с отменяется с 55P03; первая фиксируется | `pg_stat_activity`: `wait_event_type = Lock`, `blocked_by` ([снимок](db-results/totallyswipes-symptoms-1796765915-45727/1-activity.txt)); лог: `still waiting for ShareLock ... after 1005 ms`, `canceling statement due to lock timeout` |
| Две транзакции блокируют строки в разном порядке | через 1 с одна прерывается с 40P01, вторая фиксируется | `pg_stat_database.deadlocks` 0 → 1, то же в Prometheus; лог: `detected deadlock` с запросами обеих транзакций |
| `SELECT pg_sleep(30)` | отмена через 5 с, 57014 | лог: `canceling statement due to statement timeout` |
| `BEGIN`, `UPDATE`, затем бездействие | через 15 с соединение закрыто, 25P03; следующий `UPDATE` строки выполняется | `pg_stat_activity`: `idle in transaction` ([снимок](db-results/totallyswipes-symptoms-1796765915-45727/4-activity.txt)); лог: `terminating connection due to idle-in-transaction timeout` |
| 26 соединений `chat_app` при лимите 25 | 25 открыты, 26-е отклонено; `profile_app` подключается | лог: `too many connections for role "chat_app"`; метрика `pg_roles_connection_limit` |

Без таймаутов каждый случай длился бы неограниченно, удерживая соединение пула и блокировку.

## 3. Нагрузка

Сценарии те же, что 26 ноября; изменены конфигурация сервера, таймауты ролей и включён
`pg_stat_statements`. Каждый запуск — 60 секунд
([артефакты](db-results/totallyswipes-load-1796765491-43625)).

| Сценарий | Клиенты | TPS 26.11 | TPS 09.12 | Средняя задержка 09.12, мс | Ошибки |
|---|---:|---:|---:|---:|---:|
| Чтение истории | 1 | 8 259 | 7 133 | 0.140 | 0 |
| Чтение истории | 5 | 26 425 | 28 475 | 0.171 | 0 |
| Чтение истории | 10 | 32 317 | 37 325 | 0.253 | 0 |
| Отправка сообщения | 1 | 5 596 | 5 562 | 0.180 | 0 |
| Отправка сообщения | 5 | 15 341 | 18 185 | 0.271 | 0 |
| Отправка сообщения | 10 | 17 374 | 20 719 | 0.474 | 0 |

После каждого запуска отправки проверка целостности прошла: seq уникальны, идут от 1 без
пропусков и совпадают со счётчиком чата. Снижения TPS от `pg_stat_statements` и логирования
не наблюдалось. Разница с 26 ноября получена на двух одиночных прогонах на одном компьютере
и не является доказательством эффекта настроек.

По [pg_stat_statements](db-results/totallyswipes-load-1796765491-43625/pg-stats.txt) основное
время заняли UPDATE счётчика с INSERT сообщения (2,66 млн вызовов, в среднем 0,167 мс) и
чтение истории (4,37 млн вызовов, 0,038 мс). Cache hit по базе 99,91%, временных файлов нет.
В этом снимке столбец `cache_hit_pct` по запросам округлён до целого из-за целочисленного
деления; запрос в `load.sh` исправлен.

В логе за время нагрузки нет записей ERROR, FATAL, deadlock и ожиданий блокировок. Порог
250 мс превысили только два `DELETE` при подготовке данных под администратором (0,97 и 3,0 с);
у администратора нет `statement_timeout`. Запросы `chat_app` порог не превышали.

## Разбор инцидентов

| Признак | Действие |
|---|---|
| Соединения роли у `CONNECTION LIMIT` | проверить ожидание соединения в пуле сервиса и его медленные запросы; пул и лимит роли увеличивать вместе |
| `lock timeout`, `still waiting` в логе | по PID держателя из лога найти транзакцию в `pg_stat_activity` |
| `deadlock detected` | в логе запросы обеих транзакций; исправляется одинаковым порядком блокировки строк |
| `idle-in-transaction timeout` | по `app=` определить сервис с незавершённой транзакцией |
| Запрос в топе `pg_stat_statements` | `EXPLAIN (ANALYZE, BUFFERS)`, индексы |

## Ограничения

- Новый `postgresql.conf` применяется после однократного пересоздания контейнера `postgres`
  ([команда](../deploy/README.md#postgresql-конфигурация-и-мониторинг)). Деплой не перезапускает
  БД и выводит предупреждение, пока конфигурация не применена.
- Для деплоя нужен секрет `POSTGRES_EXPORTER_ENV` со строкой подключения роли `monitor`.
- Метрики пулов `go_sql_*` есть только в production. OnlineConf не публикует `/metrics`.
- Параметры памяти рассчитаны на небольшой сервер и требуют пересчёта при переезде.

## Вывод

Каждый сервис работает под отдельной ролью с минимальными правами; пароли не хранятся в
репозитории и не попадают в логи. Соединения ограничены пулом, лимитом роли и
`max_connections`, поэтому исчерпание соединений одним сервисом не блокирует остальные
сервисы и миграции. Ожидание блокировки, долгий запрос и незавершённая транзакция прерываются
через 2, 5 и 15 секунд с записью в лог и указанием сервиса. Мониторинг production показывает
соединения относительно лимитов, блокировки, deadlock, долгие транзакции, тяжёлые запросы и
пулы сервисов. Нагрузочный прогон на новой конфигурации прошёл без ошибок.
