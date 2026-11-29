BEGIN;

LOCK TABLE public.report IN ACCESS EXCLUSIVE MODE;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM public.report) THEN
        RAISE EXCEPTION 'cannot discard report reasons and review comments: export reports before rollback';
    END IF;

    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'chat_app') THEN
        REVOKE SELECT, INSERT, UPDATE ON TABLE public.report FROM chat_app;
        REVOKE USAGE ON SEQUENCE public.report_id_seq FROM chat_app;
        REVOKE SELECT ON TABLE onlineconf.admins FROM chat_app;
        REVOKE USAGE ON SCHEMA onlineconf FROM chat_app;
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
    ALTER COLUMN report_type_id SET NOT NULL,
    ALTER COLUMN body DROP NOT NULL,
    ADD CONSTRAINT report_status_valid CHECK (status IN ('pending', 'accepted', 'rejected')),
    ADD CONSTRAINT report_review_state CHECK (
        (status = 'pending' AND reviewed_by IS NULL AND reviewed_at IS NULL)
        OR
        (status IN ('accepted', 'rejected') AND reviewed_by IS NOT NULL AND reviewed_by > 0
            AND reviewed_at IS NOT NULL AND isfinite(reviewed_at)
            AND reviewed_at >= created_at AND reviewed_at <= updated_at)
    );

COMMIT;
