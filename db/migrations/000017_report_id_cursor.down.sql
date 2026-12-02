BEGIN;

DROP INDEX public.report_pending_page_idx;

CREATE INDEX report_pending_page_idx
    ON public.report (created_at DESC, id DESC)
    WHERE status = 'pending';

COMMIT;
