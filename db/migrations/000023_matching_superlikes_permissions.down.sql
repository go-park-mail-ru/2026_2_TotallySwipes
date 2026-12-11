BEGIN;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'matching_app') THEN
        REVOKE SELECT, INSERT, UPDATE ON TABLE public.superlike_wallet, public.superlike_payment FROM matching_app;
        REVOKE SELECT, INSERT ON TABLE public.swipe_operation, public.superlike_operation FROM matching_app;
        REVOKE USAGE ON SEQUENCE public.superlike_payment_id_seq,
                                 public.swipe_operation_id_seq,
                                 public.superlike_operation_id_seq
            FROM matching_app;
    END IF;
END;
$$;

COMMIT;
