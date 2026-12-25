-- +goose Up
-- Accounts already deleted here whose data in other services is still being erased.
CREATE TABLE account_erasures (
    user_id uuid PRIMARY KEY,
    requested_at timestamptz NOT NULL DEFAULT now(),
    next_attempt timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE account_erasures;
