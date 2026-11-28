BEGIN;

-- Сохраняем схему 000011 для отката и переносим данные в схему сервиса.
ALTER SCHEMA onlineconf RENAME TO onlineconf_dev3;
CREATE SCHEMA onlineconf;

CREATE TABLE onlineconf.config (
    id               BIGSERIAL PRIMARY KEY,
    scope            TEXT        NOT NULL CHECK (scope IN ('frontend', 'gateway', 'auth', 'profile', 'matching', 'chat')),
    name             TEXT        NOT NULL CHECK (name ~ '^[a-z0-9_]{1,64}$'),
    kind             TEXT        NOT NULL CHECK (kind IN ('flag', 'config')),
    value_type       TEXT        NOT NULL CHECK (value_type IN ('bool', 'number', 'string', 'array', 'json')),
    -- у флага - глобальный выключатель
    value            JSONB       NOT NULL,
    rollout_percent  SMALLINT    NULL CHECK (rollout_percent BETWEEN 0 AND 100),
    rollout_salt     TEXT        NULL CHECK (rollout_salt ~ '^[a-z0-9]{4,32}$'),
    -- {"min": 1, "max": 20, "integer": true}
    constraints      JSONB       NULL,
    client_visible   BOOLEAN     NOT NULL DEFAULT FALSE,
    description      TEXT        NOT NULL DEFAULT '' CHECK (length(description) <= 1000),
    version          INTEGER     NOT NULL DEFAULT 1 CHECK (version > 0),
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by       BIGINT      NULL,
    deleted_at       TIMESTAMPTZ NULL,
    CONSTRAINT config_flag_shape CHECK (
        (kind = 'flag' AND value_type = 'bool' AND rollout_percent IS NOT NULL AND rollout_salt IS NOT NULL)
        OR (kind = 'config' AND rollout_percent IS NULL AND rollout_salt IS NULL)
    ),
    CONSTRAINT config_value_size CHECK (pg_column_size(value) <= 65536)
);

CREATE UNIQUE INDEX config_scope_name_alive_uq ON onlineconf.config (scope, name) WHERE deleted_at IS NULL;

-- enabled = true - принудительно включён, false - исключён
CREATE TABLE onlineconf.flag_override (
    config_id   BIGINT      NOT NULL REFERENCES onlineconf.config (id) ON DELETE CASCADE,
    user_id     BIGINT      NOT NULL CHECK (user_id > 0),
    enabled     BOOLEAN     NOT NULL,
    created_by  BIGINT      NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (config_id, user_id)
);

CREATE TABLE onlineconf.history (
    id             BIGSERIAL PRIMARY KEY,
    config_id      BIGINT      NULL REFERENCES onlineconf.config (id),
    config_key     TEXT        NULL,
    action         TEXT        NOT NULL CHECK (action IN (
        'create', 'update', 'delete', 'revert', 'override_set', 'override_delete',
        'admin_add', 'admin_remove'
    )),
    before         JSONB       NULL,
    after          JSONB       NULL,
    actor_id       BIGINT      NOT NULL,
    reverted_from  BIGINT      NULL REFERENCES onlineconf.history (id),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX history_config_id_idx ON onlineconf.history (config_id, id DESC);

CREATE TABLE onlineconf.admin (
    user_id     BIGINT      PRIMARY KEY CHECK (user_id > 0),
    granted_by  BIGINT      NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- общая revision, растёт при любом изменении настроек
CREATE TABLE onlineconf.state (
    id        SMALLINT PRIMARY KEY CHECK (id = 1),
    revision  BIGINT   NOT NULL CHECK (revision > 0)
);

INSERT INTO onlineconf.state (id, revision)
SELECT id, revision + 1 FROM onlineconf_dev3.state;

WITH legacy AS (
    SELECT c.*,
        c.scope = 'profile' AND c.name = 'location_map_enabled' AND NOT EXISTS (
            SELECT 1 FROM onlineconf_dev3.configs
            WHERE scope = 'frontend' AND name = 'map_enabled'
        ) AS rename_map
    FROM onlineconf_dev3.configs c
)
INSERT INTO onlineconf.config (
    id, scope, name, kind, value_type, value, rollout_percent, rollout_salt,
    constraints, client_visible, description, version, created_at, updated_at, updated_by, deleted_at
)
SELECT
    id,
    CASE WHEN rename_map THEN 'frontend' ELSE scope END,
    CASE WHEN rename_map THEN 'map_enabled' ELSE name END,
    kind,
    CASE WHEN value_type = 'json' AND jsonb_typeof(value) = 'boolean' THEN 'bool'
         WHEN value_type = 'json' AND jsonb_typeof(value) IN ('number', 'string', 'array') THEN jsonb_typeof(value)
         ELSE value_type END,
    value, rollout_percent,
    CASE WHEN kind <> 'flag' THEN NULL
         WHEN rename_map OR (scope = 'frontend' AND name = 'map_enabled') THEN 'p0m2x7'
         WHEN scope = 'matching' AND name = 'timepad_enabled' THEN 'k3f9a1'
         ELSE 'legacy' || to_hex(id) END,
    CASE WHEN scope = 'profile' AND name = 'max_photos' AND kind = 'config' AND value_type = 'number'
         THEN '{"min": 1, "max": 20, "integer": true}'::JSONB END,
    client_visible, left(description, 1000), version, created_at, updated_at, updated_by, deleted_at
FROM legacy;

INSERT INTO onlineconf.flag_override (config_id, user_id, enabled, created_by, created_at)
SELECT config_id, user_id, enabled, created_by, created_at FROM onlineconf_dev3.flag_overrides;

INSERT INTO onlineconf.admin (user_id, granted_by, created_at)
SELECT user_id, granted_by, created_at FROM onlineconf_dev3.admins;

INSERT INTO onlineconf.history (id, config_id, config_key, action, before, after, actor_id, created_at)
SELECT h.id, h.config_id, c.scope || '.' || c.name,
       CASE h.action WHEN 'grant' THEN 'admin_add' WHEN 'revoke' THEN 'admin_remove' ELSE h.action END,
       h."before", h."after", COALESCE(h.actor_id, 0), h.created_at
FROM onlineconf_dev3.history h
LEFT JOIN onlineconf.config c ON c.id = h.config_id
WHERE h.entity IN ('config', 'flag', 'admin');

SELECT setval('onlineconf.config_id_seq', COALESCE(max(id), 1), count(*) > 0) FROM onlineconf.config;
SELECT setval('onlineconf.history_id_seq', COALESCE(max(id), 1), count(*) > 0) FROM onlineconf.history;

WITH defaults (scope, name, kind, value_type, value, rollout_percent, rollout_salt, constraints, client_visible, description) AS (
    VALUES
    ('matching', 'timepad_enabled', 'flag', 'bool', 'true'::JSONB, 100, 'k3f9a1', NULL::JSONB, TRUE,
     'Подбор мест для свидания через Timepad: кнопка на фронте и создание нового подбора на бэке'),
    ('matching', 'timepad_events_limit', 'config', 'number', '10', NULL, NULL, '{"min": 1, "max": 30, "integer": true}', FALSE,
     'Сколько мероприятий в новом подборе'),
    ('profile', 'max_photos', 'config', 'number', '6', NULL, NULL, '{"min": 1, "max": 20, "integer": true}', TRUE,
     'Максимальное количество фото в анкете'),
    ('profile', 'photo_upload_policy', 'config', 'json',
     '{"max_file_size_mb": 5, "allowed_mime_types": ["image/jpeg", "image/png", "image/webp"]}', NULL, NULL, NULL, TRUE,
     'Допустимые форматы и размер фото: фронт проверяет до загрузки, бэк — содержимое файла'),
    ('frontend', 'map_enabled', 'flag', 'bool', 'true', 100, 'p0m2x7', NULL, TRUE,
     'Карта Leaflet в профиле. Определение по геолокации доступно и без карты')
)
INSERT INTO onlineconf.config (scope, name, kind, value_type, value, rollout_percent, rollout_salt, constraints, client_visible, description)
SELECT d.* FROM defaults d
WHERE NOT EXISTS (
    SELECT 1 FROM onlineconf.config c WHERE c.scope = d.scope AND c.name = d.name
);

COMMIT;
