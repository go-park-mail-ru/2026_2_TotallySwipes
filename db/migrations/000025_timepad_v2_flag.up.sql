BEGIN;

-- Флаг включён с нулевой раскаткой: новый API получают только пользователи из персональных включений.
INSERT INTO onlineconf.config (scope, name, kind, value_type, value, rollout_percent, rollout_salt, client_visible, description)
SELECT 'matching', 'timepad_v2', 'flag', 'bool', 'true'::JSONB, 0, 'v2tp25', FALSE,
       'Подбор мест через новый API Timepad вместо старого'
WHERE NOT EXISTS (
    SELECT 1 FROM onlineconf.config WHERE scope = 'matching' AND name = 'timepad_v2' AND deleted_at IS NULL
);

UPDATE onlineconf.state SET revision = revision + 1 WHERE id = 1;

COMMIT;
