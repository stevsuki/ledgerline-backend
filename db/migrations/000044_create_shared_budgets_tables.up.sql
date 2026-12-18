-- A budget kept by several accounts at once. It is a small ledger of its own:
-- members record what they put into the pot and what they spent from it, per
-- shared category. Nothing here touches a member's own wallets or transactions,
-- so one household's figures never leak into another account's books.
CREATE TABLE IF NOT EXISTS shared_budgets (
    id         UUID NOT NULL PRIMARY KEY,
    owner_id   UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name       VARCHAR(100) NOT NULL,
    currency   VARCHAR(3) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by UUID REFERENCES users (id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_by UUID REFERENCES users (id) ON DELETE SET NULL,
    deleted_at TIMESTAMPTZ,
    deleted_by UUID REFERENCES users (id) ON DELETE SET NULL,
    CONSTRAINT shared_budgets_currency_check CHECK (currency IN ('IDR', 'USD', 'SGD'))
);

CREATE INDEX IF NOT EXISTS shared_budgets_owner_idx ON shared_budgets (owner_id) WHERE deleted_at IS NULL;

-- One row per person on a budget. An invitation is a row with an email and no
-- user yet, so somebody can be invited before they register; accepting it
-- fills user_id. Removing a member deletes the row, while what they recorded stays.
CREATE TABLE IF NOT EXISTS shared_budget_members (
    id               UUID NOT NULL PRIMARY KEY,
    shared_budget_id UUID NOT NULL REFERENCES shared_budgets (id) ON DELETE CASCADE,
    user_id          UUID REFERENCES users (id) ON DELETE CASCADE,
    email            VARCHAR(255) NOT NULL,
    role             VARCHAR(10) NOT NULL,
    status           VARCHAR(10) NOT NULL,
    invited_by       UUID REFERENCES users (id) ON DELETE SET NULL,
    joined_at        TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT shared_budget_members_role_check   CHECK (role IN ('owner', 'member')),
    CONSTRAINT shared_budget_members_status_check CHECK (status IN ('invited', 'active')),
    CONSTRAINT shared_budget_members_user_check   CHECK ((status = 'active') = (user_id IS NOT NULL))
);

CREATE UNIQUE INDEX IF NOT EXISTS shared_budget_members_email_unique_idx
    ON shared_budget_members (shared_budget_id, LOWER(email));
CREATE UNIQUE INDEX IF NOT EXISTS shared_budget_members_user_unique_idx
    ON shared_budget_members (shared_budget_id, user_id) WHERE user_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS shared_budget_members_user_idx
    ON shared_budget_members (user_id) WHERE user_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS shared_budget_members_invite_idx
    ON shared_budget_members (LOWER(email)) WHERE status = 'invited';

-- The budget's limit is the sum of these, never stored on its own.
CREATE TABLE IF NOT EXISTS shared_budget_categories (
    id               UUID NOT NULL PRIMARY KEY,
    shared_budget_id UUID NOT NULL REFERENCES shared_budgets (id) ON DELETE CASCADE,
    name             VARCHAR(100) NOT NULL,
    monthly_limit    BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by UUID REFERENCES users (id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_by UUID REFERENCES users (id) ON DELETE SET NULL,
    deleted_at TIMESTAMPTZ,
    deleted_by UUID REFERENCES users (id) ON DELETE SET NULL,
    CONSTRAINT shared_budget_categories_limit_check CHECK (monthly_limit > 0)
);

CREATE INDEX IF NOT EXISTS shared_budget_categories_budget_idx
    ON shared_budget_categories (shared_budget_id, created_at) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS shared_budget_categories_name_unique_idx
    ON shared_budget_categories (shared_budget_id, LOWER(name)) WHERE deleted_at IS NULL;

-- Money into the pot (contribution) or out of it (expense, always under a
-- category). Amounts are positive; the kind says which way it went. A mistake
-- is corrected by deleting the row, as with goal contributions.
CREATE TABLE IF NOT EXISTS shared_budget_entries (
    id               UUID NOT NULL PRIMARY KEY,
    shared_budget_id UUID NOT NULL REFERENCES shared_budgets (id) ON DELETE CASCADE,
    user_id          UUID REFERENCES users (id) ON DELETE SET NULL,
    kind             VARCHAR(12) NOT NULL,
    category_id      UUID REFERENCES shared_budget_categories (id) ON DELETE RESTRICT,
    amount           BIGINT NOT NULL,
    occurred_on      DATE NOT NULL,
    note             VARCHAR(255) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by UUID REFERENCES users (id) ON DELETE SET NULL,
    CONSTRAINT shared_budget_entries_kind_check     CHECK (kind IN ('contribution', 'expense')),
    CONSTRAINT shared_budget_entries_amount_check   CHECK (amount > 0),
    CONSTRAINT shared_budget_entries_category_check CHECK ((kind = 'expense') = (category_id IS NOT NULL))
);

CREATE INDEX IF NOT EXISTS shared_budget_entries_budget_idx
    ON shared_budget_entries (shared_budget_id, occurred_on DESC);
CREATE INDEX IF NOT EXISTS shared_budget_entries_category_idx
    ON shared_budget_entries (category_id) WHERE category_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS shared_budget_entries_user_idx
    ON shared_budget_entries (user_id) WHERE user_id IS NOT NULL;
