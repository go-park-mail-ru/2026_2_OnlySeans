CREATE TABLE push_subscription (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    account_id bigint NOT NULL REFERENCES account(id) ON DELETE CASCADE,
    endpoint text NOT NULL UNIQUE CHECK (length(endpoint) BETWEEN 1 AND 2048),
    p256dh text NOT NULL,
    auth text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX push_subscription_account_idx ON push_subscription(account_id);

CREATE TABLE notification_push_outbox (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    notification_id bigint NOT NULL REFERENCES notification(id) ON DELETE CASCADE,
    subscription_id bigint NOT NULL REFERENCES push_subscription(id) ON DELETE CASCADE,
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    locked_until timestamptz,
    lease_token uuid,
    delivered_at timestamptz,
    cancelled_at timestamptz,
    last_status integer,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE(notification_id,subscription_id)
);
CREATE INDEX notification_push_pending_idx ON notification_push_outbox(next_attempt_at,id)
    WHERE delivered_at IS NULL AND cancelled_at IS NULL;
