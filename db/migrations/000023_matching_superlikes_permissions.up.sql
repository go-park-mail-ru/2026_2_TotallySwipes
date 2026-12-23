BEGIN;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'matching_app') THEN
        -- Matching обращается к таблицам суперлайков в схеме public.
        GRANT USAGE ON SCHEMA public TO matching_app;

        -- Matching создаёт счета, меняет баланс и сохраняет состояния покупок ЮKassa.
        GRANT SELECT, INSERT, UPDATE ON TABLE public.superlike_wallet, public.superlike_payment TO matching_app;

        -- Matching читает и добавляет операции свайпов и историю начислений и списаний.
        GRANT SELECT, INSERT ON TABLE public.swipe_operation, public.superlike_operation TO matching_app;

        -- Matching использует генераторы ID покупок, свайпов и операций суперлайков.
        GRANT USAGE ON SEQUENCE public.superlike_payment_id_seq,
                                public.swipe_operation_id_seq,
                                public.superlike_operation_id_seq
            TO matching_app;
    END IF;
END;
$$;

COMMIT;
