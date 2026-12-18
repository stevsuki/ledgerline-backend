CREATE TABLE IF NOT EXISTS goals (
    id            UUID NOT NULL PRIMARY KEY,
    user_id       UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- Where the money is kept; the goal is counted in this wallet's currency.
    wallet_id     UUID NOT NULL REFERENCES wallets (id) ON DELETE RESTRICT,
    name          VARCHAR(100) NOT NULL,
    icon          VARCHAR(50) NOT NULL DEFAULT '',
    target_amount BIGINT NOT NULL,
    currency      VARCHAR(3) NOT NULL,
    target_date   DATE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by UUID REFERENCES users (id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_by UUID REFERENCES users (id) ON DELETE SET NULL,
    deleted_at TIMESTAMPTZ,
    deleted_by UUID REFERENCES users (id) ON DELETE SET NULL,
    CONSTRAINT goals_currency_check CHECK (currency IN ('IDR', 'USD', 'SGD')),
    CONSTRAINT goals_target_check   CHECK (target_amount > 0)
);

CREATE INDEX IF NOT EXISTS goals_user_id_idx ON goals (user_id, created_at) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS goals_wallet_id_idx ON goals (wallet_id);

CREATE UNIQUE INDEX IF NOT EXISTS goals_user_name_unique_idx
    ON goals (user_id, LOWER(name)) WHERE deleted_at IS NULL;

-- Saved is summed from here and never stored. A withdrawal is a negative row,
-- so a mistake is corrected by deleting the row rather than editing it.
CREATE TABLE IF NOT EXISTS goal_contributions (
    id             UUID NOT NULL PRIMARY KEY,
    goal_id        UUID NOT NULL REFERENCES goals (id) ON DELETE CASCADE,
    user_id        UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    amount         BIGINT NOT NULL,
    contributed_on DATE NOT NULL,
    note           VARCHAR(255) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by UUID REFERENCES users (id) ON DELETE SET NULL,
    CONSTRAINT goal_contributions_amount_check CHECK (amount <> 0)
);

CREATE INDEX IF NOT EXISTS goal_contributions_goal_idx
    ON goal_contributions (goal_id, contributed_on DESC);
CREATE INDEX IF NOT EXISTS goal_contributions_user_id_idx ON goal_contributions (user_id);
