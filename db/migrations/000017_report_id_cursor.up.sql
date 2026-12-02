BEGIN;

DROP INDEX public.report_pending_page_idx;

CREATE INDEX report_pending_page_idx
    ON public.report (id DESC)
    WHERE status = 'pending';

COMMIT;
