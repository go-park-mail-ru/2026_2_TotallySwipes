BEGIN;

-- не применится, пока у кого-то больше шести фото
ALTER TABLE photo
    DROP CONSTRAINT photo_position_valid,
    ADD CONSTRAINT photo_position_valid CHECK (position BETWEEN 1 AND 6);

COMMIT;
