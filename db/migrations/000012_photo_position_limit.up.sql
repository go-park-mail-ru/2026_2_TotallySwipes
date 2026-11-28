BEGIN;

-- лимит фото задаётся в OnlineConf (profile.max_photos, 1..20)
ALTER TABLE photo
    DROP CONSTRAINT photo_position_valid,
    ADD CONSTRAINT photo_position_valid CHECK (position BETWEEN 1 AND 20);

COMMIT;
