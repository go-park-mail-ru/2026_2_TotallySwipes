BEGIN;

CREATE TABLE public.superlike_wallet (
    user_id BIGINT PRIMARY KEY REFERENCES public."user" (id) ON DELETE RESTRICT ON UPDATE RESTRICT,
    balance BIGINT NOT NULL DEFAULT 0,
    version BIGINT NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT superlike_wallet_user_id_positive CHECK (user_id > 0),
    CONSTRAINT superlike_wallet_balance_nonnegative CHECK (balance >= 0),
    CONSTRAINT superlike_wallet_version_nonnegative CHECK (version >= 0),
    CONSTRAINT superlike_wallet_updated_at_finite CHECK (isfinite(updated_at))
);

CREATE TABLE public.superlike_payment (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES public."user" (id) ON DELETE RESTRICT ON UPDATE RESTRICT,
    provider_payment_id TEXT UNIQUE,
    idempotency_key UUID NOT NULL,
    provider_idempotency_key UUID NOT NULL UNIQUE,
    quantity INTEGER NOT NULL,
    amount NUMERIC(12, 2) NOT NULL,
    currency TEXT NOT NULL DEFAULT 'RUB',
    status TEXT NOT NULL DEFAULT 'creating',
    return_url TEXT NOT NULL,
    confirmation_url TEXT,
    credited_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT superlike_payment_id_positive CHECK (id > 0),
    CONSTRAINT superlike_payment_user_key_unique UNIQUE (user_id, idempotency_key),
    CONSTRAINT superlike_payment_provider_id_valid CHECK (
        provider_payment_id IS NULL OR
        (char_length(provider_payment_id) BETWEEN 1 AND 128 AND provider_payment_id ~ '[^[:space:]]')
    ),
    CONSTRAINT superlike_payment_quantity_valid CHECK (quantity BETWEEN 1 AND 100),
    CONSTRAINT superlike_payment_amount_positive CHECK (amount > 0 AND amount <> 'NaN'::numeric),
    CONSTRAINT superlike_payment_currency_valid CHECK (currency = 'RUB'),
    CONSTRAINT superlike_payment_status_valid CHECK (status IN ('creating', 'pending', 'succeeded', 'canceled')),
    CONSTRAINT superlike_payment_provider_required CHECK (status = 'creating' OR provider_payment_id IS NOT NULL),
    CONSTRAINT superlike_payment_return_url_valid CHECK (
        char_length(return_url) BETWEEN 1 AND 2048 AND return_url ~ '[^[:space:]]'
    ),
    CONSTRAINT superlike_payment_confirmation_url_valid CHECK (
        confirmation_url IS NULL OR
        (char_length(confirmation_url) BETWEEN 1 AND 2048 AND confirmation_url ~ '[^[:space:]]')
    ),
    CONSTRAINT superlike_payment_completed_url_empty CHECK (
        status IN ('creating', 'pending') OR confirmation_url IS NULL
    ),
    CONSTRAINT superlike_payment_credit_state CHECK (
        (status = 'succeeded' AND credited_at IS NOT NULL)
        OR (status <> 'succeeded' AND credited_at IS NULL)
    ),
    CONSTRAINT superlike_payment_credited_at_valid CHECK (
        credited_at IS NULL OR
        (isfinite(credited_at) AND credited_at >= created_at AND credited_at <= updated_at)
    ),
    CONSTRAINT superlike_payment_created_at_finite CHECK (isfinite(created_at)),
    CONSTRAINT superlike_payment_updated_at_finite CHECK (isfinite(updated_at)),
    CONSTRAINT superlike_payment_updated_not_before_created CHECK (updated_at >= created_at)
);

CREATE INDEX superlike_payment_user_idx ON public.superlike_payment (user_id, id DESC);
CREATE INDEX superlike_payment_unfinished_idx ON public.superlike_payment (updated_at, id)
    WHERE status IN ('creating', 'pending');

CREATE TABLE public.swipe_operation (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES public."user" (id) ON DELETE RESTRICT ON UPDATE RESTRICT,
    idempotency_key UUID NOT NULL,
    target_user_id BIGINT NOT NULL REFERENCES public."user" (id) ON DELETE RESTRICT ON UPDATE RESTRICT,
    action TEXT NOT NULL,
    match_id BIGINT REFERENCES public."match" (id) ON DELETE RESTRICT ON UPDATE RESTRICT,
    match_created BOOLEAN NOT NULL DEFAULT FALSE,
    match_reason TEXT,
    balance_after BIGINT NOT NULL,
    balance_version BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT swipe_operation_id_positive CHECK (id > 0),
    CONSTRAINT swipe_operation_user_key_unique UNIQUE (user_id, idempotency_key),
    CONSTRAINT swipe_operation_not_self CHECK (user_id <> target_user_id),
    CONSTRAINT swipe_operation_action_valid CHECK (action IN ('like', 'dislike', 'super_like')),
    CONSTRAINT swipe_operation_match_reason_valid CHECK (match_reason IN ('mutual_like', 'super_like')),
    CONSTRAINT swipe_operation_match_state CHECK (
        (match_id IS NULL AND match_created = FALSE AND match_reason IS NULL)
        OR (match_id IS NOT NULL AND match_reason IS NOT NULL)
    ),
    CONSTRAINT swipe_operation_balance_nonnegative CHECK (balance_after >= 0),
    CONSTRAINT swipe_operation_version_nonnegative CHECK (balance_version >= 0),
    CONSTRAINT swipe_operation_created_at_finite CHECK (isfinite(created_at))
);

CREATE TABLE public.superlike_operation (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES public.superlike_wallet (user_id) ON DELETE RESTRICT ON UPDATE RESTRICT,
    kind TEXT NOT NULL,
    delta BIGINT NOT NULL,
    balance_after BIGINT NOT NULL,
    balance_version BIGINT NOT NULL,
    payment_id BIGINT UNIQUE REFERENCES public.superlike_payment (id) ON DELETE RESTRICT ON UPDATE RESTRICT,
    swipe_operation_id BIGINT UNIQUE REFERENCES public.swipe_operation (id) ON DELETE RESTRICT ON UPDATE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT superlike_operation_id_positive CHECK (id > 0),
    CONSTRAINT superlike_operation_user_version_unique UNIQUE (user_id, balance_version),
    CONSTRAINT superlike_operation_kind_valid CHECK (kind IN ('purchase', 'spend')),
    CONSTRAINT superlike_operation_source_valid CHECK (
        (kind = 'purchase' AND delta > 0 AND payment_id IS NOT NULL AND swipe_operation_id IS NULL)
        OR (kind = 'spend' AND delta = -1 AND payment_id IS NULL AND swipe_operation_id IS NOT NULL)
    ),
    CONSTRAINT superlike_operation_balance_nonnegative CHECK (balance_after >= 0),
    CONSTRAINT superlike_operation_version_positive CHECK (balance_version > 0),
    CONSTRAINT superlike_operation_created_at_finite CHECK (isfinite(created_at))
);

CREATE INDEX superlike_operation_user_idx ON public.superlike_operation (user_id, id DESC);

COMMIT;
