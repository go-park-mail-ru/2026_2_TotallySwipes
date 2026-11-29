BEGIN;

ALTER TABLE public.report
    DROP CONSTRAINT report_status_valid,
    DROP CONSTRAINT report_review_state,
    ALTER COLUMN report_type_id DROP NOT NULL,
    ALTER COLUMN body SET NOT NULL,
    ADD COLUMN reason TEXT NOT NULL DEFAULT 'other',
    ADD COLUMN review_comment TEXT;

UPDATE public.report SET status = 'resolved' WHERE status = 'accepted';

UPDATE public.report AS report
SET reason = category.name
FROM public.report_type AS category
WHERE category.id = report.report_type_id
    AND category.name IN (
        'spam', 'scam', 'fake_profile', 'harassment',
        'threats', 'inappropriate_content', 'other'
    );

ALTER TABLE public.report
    ADD CONSTRAINT report_reason_valid CHECK (
        reason IN ('spam', 'scam', 'fake_profile', 'harassment',
                   'threats', 'inappropriate_content', 'other')
    ),
    ADD CONSTRAINT report_status_valid CHECK (status IN ('pending', 'resolved', 'rejected')),
    ADD CONSTRAINT report_review_comment_valid CHECK (
        review_comment IS NULL OR char_length(review_comment) <= 1000
    ),
    ADD CONSTRAINT report_review_state CHECK (
        (status = 'pending' AND reviewed_by IS NULL AND reviewed_at IS NULL AND review_comment IS NULL)
        OR
        (status IN ('resolved', 'rejected') AND reviewed_by IS NOT NULL AND reviewed_by > 0
            AND reviewed_at IS NOT NULL AND isfinite(reviewed_at)
            AND reviewed_at >= created_at AND reviewed_at <= updated_at)
    );

CREATE INDEX report_pending_page_idx
    ON public.report (created_at DESC, id DESC)
    WHERE status = 'pending';

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'chat_app') THEN
        -- Chat читает очередь, создаёт жалобы и сохраняет результат рассмотрения.
        GRANT SELECT, INSERT, UPDATE ON TABLE public.report TO chat_app;

        -- Chat использует генератор ID жалоб.
        GRANT USAGE ON SEQUENCE public.report_id_seq TO chat_app;

        -- Chat обращается к схеме с таблицей администраторов.
        GRANT USAGE ON SCHEMA onlineconf TO chat_app;

        -- Chat проверяет права администратора перед просмотром и рассмотрением жалоб.
        GRANT SELECT ON TABLE onlineconf.admins TO chat_app;
    END IF;
END;
$$;

COMMIT;
