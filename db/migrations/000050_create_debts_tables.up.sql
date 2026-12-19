-- Money owed between this account and somebody outside it: a loan taken
-- (payable) or a loan given (receivable). The other side is a free-text name,
-- not an account, because they rarely use Ledgerline.
--
-- Like a transfer it is neither income nor expense: no report counts it. It
-- moves a wallet's balance instead, read through debt_wallet_movements below.
-- The amount still owed is never stored; it is the amount less its payments.
CREATE TABLE IF NOT EXISTS debts (
    id           UUID         NOT NULL PRIMARY KEY,
    user_id      UUID         NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    direction    VARCHAR(10)  NOT NULL,
    counterparty VARCHAR(100) NOT NULL,
    -- Where the borrowed money arrived, or where the lent money left from.
    wallet_id    UUID         NOT NULL REFERENCES wallets (id) ON DELETE RESTRICT,
    amount       BIGINT       NOT NULL,
    currency     VARCHAR(3)   NOT NULL,
    occurred_at  TIMESTAMPTZ  NOT NULL,
    due_date     DATE,
    note         VARCHAR(255) NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by   UUID REFERENCES users (id) ON DELETE SET NULL,
    updated_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_by   UUID REFERENCES users (id) ON DELETE SET NULL,
    deleted_at   TIMESTAMPTZ,
    deleted_by   UUID REFERENCES users (id) ON DELETE SET NULL,
    CONSTRAINT debts_direction_check CHECK (direction IN ('payable', 'receivable')),
    CONSTRAINT debts_amount_check    CHECK (amount > 0),
    CONSTRAINT debts_currency_check  CHECK (currency IN ('IDR', 'USD', 'SGD'))
);

CREATE INDEX IF NOT EXISTS debts_user_occurred_idx
    ON debts (user_id, occurred_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS debts_wallet_idx ON debts (wallet_id, occurred_at);

-- A repayment, either way. A mistake is corrected by deleting the row, as with
-- goal contributions. Each one names its own wallet: a loan taken into BCA may
-- well be paid back from cash. The currency is always the debt's.
CREATE TABLE IF NOT EXISTS debt_payments (
    id         UUID         NOT NULL PRIMARY KEY,
    debt_id    UUID         NOT NULL REFERENCES debts (id) ON DELETE CASCADE,
    user_id    UUID         NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    wallet_id  UUID         NOT NULL REFERENCES wallets (id) ON DELETE RESTRICT,
    amount     BIGINT       NOT NULL,
    currency   VARCHAR(3)   NOT NULL,
    paid_at    TIMESTAMPTZ  NOT NULL,
    note       VARCHAR(255) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by UUID REFERENCES users (id) ON DELETE SET NULL,
    CONSTRAINT debt_payments_amount_check   CHECK (amount > 0),
    CONSTRAINT debt_payments_currency_check CHECK (currency IN ('IDR', 'USD', 'SGD'))
);

CREATE INDEX IF NOT EXISTS debt_payments_debt_idx ON debt_payments (debt_id, paid_at DESC);
CREATE INDEX IF NOT EXISTS debt_payments_wallet_idx ON debt_payments (wallet_id, paid_at);
CREATE INDEX IF NOT EXISTS debt_payments_user_id_idx ON debt_payments (user_id);

-- What debts do to wallets, signed as the wallet sees it: borrowing and being
-- paid back bring money in, lending and paying back take it out. A removed debt
-- takes its payments with it.
CREATE OR REPLACE VIEW debt_wallet_movements AS
SELECT d.user_id,
       d.wallet_id,
       d.currency,
       d.occurred_at,
       CASE d.direction WHEN 'payable' THEN d.amount ELSE -d.amount END AS amount
FROM debts d
WHERE d.deleted_at IS NULL
UNION ALL
SELECT p.user_id,
       p.wallet_id,
       p.currency,
       p.paid_at AS occurred_at,
       CASE d.direction WHEN 'payable' THEN -p.amount ELSE p.amount END AS amount
FROM debt_payments p
JOIN debts d ON d.id = p.debt_id
WHERE d.deleted_at IS NULL;

-- The screen, under `money` after Recurring.
INSERT INTO menus (id, parent_id, code, name, path, icon, sort_order) VALUES
    ('b0000000-0000-0000-0000-000000000016', 'a0000000-0000-0000-0000-000000000002', 'debts', 'Debts', NULL, 'lucide:handshake',
     (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM menus WHERE parent_id = 'a0000000-0000-0000-0000-000000000002'))
ON CONFLICT (id) DO NOTHING;

-- Whoever may record transactions may record debts, with the same rights.
INSERT INTO role_menu_permissions (role_id, menu_id, can_create, can_read, can_update, can_delete, can_approve)
SELECT role_id, 'b0000000-0000-0000-0000-000000000016', can_create, can_read, can_update, can_delete, can_approve
FROM role_menu_permissions
WHERE menu_id = 'b0000000-0000-0000-0000-000000000002'
ON CONFLICT (role_id, menu_id) DO NOTHING;
