BEGIN;

ALTER TABLE public."match"
    ADD COLUMN creation_reason TEXT NOT NULL DEFAULT 'mutial_like',
    ADD COLUMN initiator_user_id BIGINT,
    ADD CONSTRAINT match_creation_reason_valid CHECK (creation_reason IN ('mutial_like', 'super_like')),
    ADD CONSTRAINT match_initiator_user FOREIGN KEY (initiator_user_id)
        REFERENCES public."user" (id) ON DELETE CASCADE ON UPDATE RESTRICT,
    ADD CONSTRAINT match_initiator_member CHECK (
        initiator_user_id IS NULL OR initiator_user_id IN (first_user_id, second_user_id)
    );

ALTER TABLE public.swipe_operation
    DROP CONSTRAINT swipe_operation_match_reason_valid;

UPDATE public.swipe_operation
SET match_reason = 'mutial_like'
WHERE match_reason = 'mutual_like';

ALTER TABLE public.swipe_operation
    ADD CONSTRAINT swipe_operation_match_reason_valid CHECK (match_reason IN ('mutial_like', 'super_like'));

COMMIT;
