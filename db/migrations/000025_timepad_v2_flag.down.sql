BEGIN;

-- Мягкое удаление: на настройку может ссылаться история изменений.
UPDATE onlineconf.config SET deleted_at = now() WHERE scope = 'matching' AND name = 'timepad_v2' AND deleted_at IS NULL;

UPDATE onlineconf.state SET revision = revision + 1 WHERE id = 1;

COMMIT;
