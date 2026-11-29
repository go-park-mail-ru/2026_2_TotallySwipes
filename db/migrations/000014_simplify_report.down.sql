BEGIN;

LOCK TABLE public.report IN ACCESS EXCLUSIVE MODE;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM public.report) THEN
        RAISE EXCEPTION 'cannot restore report categories and review data: export reports before rollback';
    END IF;

    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'chat_app') THEN
        REVOKE INSERT (author_id, reported_user_id, body), SELECT (id)
            ON TABLE public.report FROM chat_app;
        REVOKE USAGE ON SEQUENCE public.report_id_seq FROM chat_app;
    END IF;
END;
$$;

ALTER TABLE public.report
    ALTER COLUMN body DROP NOT NULL,
    ADD COLUMN report_type_id BIGINT NOT NULL,
    ADD COLUMN updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    ADD COLUMN status TEXT NOT NULL DEFAULT 'pending',
    ADD COLUMN reviewed_by BIGINT,
    ADD COLUMN reviewed_at TIMESTAMPTZ,
    ADD CONSTRAINT report_type_ref FOREIGN KEY (report_type_id)
        REFERENCES public.report_type (id) ON DELETE RESTRICT ON UPDATE RESTRICT,
    ADD CONSTRAINT report_updated_at_finite CHECK (isfinite(updated_at)),
    ADD CONSTRAINT report_updated_not_before_created CHECK (updated_at >= created_at),
    ADD CONSTRAINT report_status_valid CHECK (status IN ('pending', 'accepted', 'rejected')),
    ADD CONSTRAINT report_review_state CHECK (
        (status = 'pending' AND reviewed_by IS NULL AND reviewed_at IS NULL)
        OR
        (status IN ('accepted', 'rejected') AND reviewed_by IS NOT NULL AND reviewed_by > 0
            AND reviewed_at IS NOT NULL AND isfinite(reviewed_at)
            AND reviewed_at >= created_at AND reviewed_at <= updated_at)
    );

ALTER TABLE public.report
    ADD CONSTRAINT report_body_required CHECK (body IS NOT NULL) NOT VALID;

CREATE INDEX report_queue_idx ON public.report(status, created_at, id);

COMMIT;
