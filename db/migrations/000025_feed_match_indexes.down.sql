BEGIN;

DROP INDEX IF EXISTS public.match_second_user_idx;
DROP INDEX IF EXISTS public.swipe_target_idx;
DROP INDEX IF EXISTS public.user_location_city_idx;

COMMIT;
