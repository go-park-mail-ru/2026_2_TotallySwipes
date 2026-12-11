BEGIN;

ALTER TABLE public.swipe_operation
    DROP CONSTRAINT swipe_operation_match_reason_valid;

UPDATE public.swipe_operation
SET match_reason = 'mutual_like'
WHERE match_reason = 'mutial_like';

ALTER TABLE public.swipe_operation
    ADD CONSTRAINT swipe_operation_match_reason_valid CHECK (match_reason IN ('mutual_like', 'super_like'));

ALTER TABLE public."match"
    DROP COLUMN initiator_user_id,
    DROP COLUMN creation_reason;

COMMIT;
