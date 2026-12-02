BEGIN;

ALTER TABLE public.report
    ADD COLUMN reason TEXT NOT NULL DEFAULT 'other',
    ADD COLUMN status TEXT NOT NULL DEFAULT 'pending',
    ADD COLUMN reviewed_by BIGINT,
    ADD COLUMN reviewed_at TIMESTAMPTZ,
    ADD COLUMN review_comment TEXT;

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
            AND reviewed_at >= created_at)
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
        GRANT SELECT ON TABLE onlineconf.admin TO chat_app;
    END IF;
END;
$$;

COMMIT;
