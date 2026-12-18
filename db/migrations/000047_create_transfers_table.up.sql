-- Money moved between two of an account's own wallets: a top-up, a cash
-- withdrawal, a card payment. It is neither income nor expense, so it lives
-- outside transactions and no report counts it; only the two balances read it.
-- Each side keeps its own amount and currency, because the bank's rate on a
-- cross-currency transfer is a fact about that transfer, not one to look up.
CREATE TABLE IF NOT EXISTS transfers (
    id             UUID        NOT NULL PRIMARY KEY,
    user_id        UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    from_wallet_id UUID        NOT NULL REFERENCES wallets (id) ON DELETE RESTRICT,
    to_wallet_id   UUID        NOT NULL REFERENCES wallets (id) ON DELETE RESTRICT,
    amount_out     BIGINT      NOT NULL,
    currency_out   VARCHAR(3)  NOT NULL,
    amount_in      BIGINT      NOT NULL,
    currency_in    VARCHAR(3)  NOT NULL,
    note           VARCHAR(255) NOT NULL DEFAULT '',
    occurred_at    TIMESTAMPTZ NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by     UUID REFERENCES users (id) ON DELETE SET NULL,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_by     UUID REFERENCES users (id) ON DELETE SET NULL,
    deleted_at     TIMESTAMPTZ,
    deleted_by     UUID REFERENCES users (id) ON DELETE SET NULL,
    CONSTRAINT transfers_wallets_check      CHECK (from_wallet_id <> to_wallet_id),
    CONSTRAINT transfers_amount_check       CHECK (amount_out > 0 AND amount_in > 0),
    CONSTRAINT transfers_same_money_check   CHECK (currency_out <> currency_in OR amount_out = amount_in),
    CONSTRAINT transfers_currency_out_check CHECK (currency_out IN ('IDR', 'USD', 'SGD')),
    CONSTRAINT transfers_currency_in_check  CHECK (currency_in IN ('IDR', 'USD', 'SGD'))
);

CREATE INDEX IF NOT EXISTS transfers_user_occurred_idx
    ON transfers (user_id, occurred_at DESC) WHERE deleted_at IS NULL;

-- What a wallet's running balance reads, once from each side.
CREATE INDEX IF NOT EXISTS transfers_from_wallet_idx ON transfers (from_wallet_id, occurred_at);
CREATE INDEX IF NOT EXISTS transfers_to_wallet_idx ON transfers (to_wallet_id, occurred_at);
