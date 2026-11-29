BEGIN;

LOCK TABLE public.report IN ACCESS EXCLUSIVE MODE;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM public.report) THEN
        RAISE EXCEPTION 'cannot discard report reasons and review comments: export reports before rollback';
    END IF;

    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'chat_app') THEN
        REVOKE SELECT, INSERT, UPDATE ON TABLE public.report FROM chat_app;
        REVOKE SELECT ON TABLE onlineconf.admin FROM chat_app;
        REVOKE USAGE ON SCHEMA onlineconf FROM chat_app;

        -- Chat сохраняет жалобы согласно контракту до добавления рассмотрения.
        GRANT INSERT (author_id, reported_user_id, body), SELECT (id)
            ON TABLE public.report TO chat_app;
    END IF;
END;
$$;

DROP INDEX public.report_pending_page_idx;

ALTER TABLE public.report
    DROP CONSTRAINT report_reason_valid,
    DROP CONSTRAINT report_status_valid,
    DROP CONSTRAINT report_review_comment_valid,
    DROP CONSTRAINT report_review_state,
    DROP COLUMN reason,
    DROP COLUMN review_comment,
    DROP COLUMN status,
    DROP COLUMN reviewed_by,
    DROP COLUMN reviewed_at;

COMMIT;
