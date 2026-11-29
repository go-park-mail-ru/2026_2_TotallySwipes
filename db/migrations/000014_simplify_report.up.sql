BEGIN;

DROP INDEX public.report_queue_idx;

ALTER TABLE public.report
    DROP COLUMN report_type_id,
    DROP COLUMN status,
    DROP COLUMN reviewed_by,
    DROP COLUMN reviewed_at,
    DROP COLUMN updated_at,
    DROP CONSTRAINT report_body_required,
    ALTER COLUMN body SET NOT NULL;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'chat_app') THEN
        -- Chat сохраняет автора, адресата и текст жалобы.
        GRANT INSERT (author_id, reported_user_id, body) ON TABLE public.report TO chat_app;

        -- Chat получает ID созданной жалобы через RETURNING id.
        GRANT SELECT (id) ON TABLE public.report TO chat_app;

        -- Chat использует генератор ID жалоб.
        GRANT USAGE ON SEQUENCE public.report_id_seq TO chat_app;
    END IF;
END;
$$;

COMMIT;
