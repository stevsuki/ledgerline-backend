-- Two-factor authentication (TOTP), opt-in per account.
--
-- A row in user_two_factor with enabled_at NULL is a setup in progress: the
-- secret has been shown to the user but no code from it has been proved yet.
-- The secret is stored encrypted (AES-GCM), never in the clear.
-- last_used_step blocks a code from being replayed inside its 30s window.
CREATE TABLE IF NOT EXISTS user_two_factor (
    user_id          UUID        NOT NULL PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    secret_encrypted TEXT        NOT NULL,
    enabled_at       TIMESTAMPTZ,
    last_used_step   BIGINT      NOT NULL DEFAULT 0,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- One-time codes for when the authenticator is lost. Only a SHA-256 hash is kept.
CREATE TABLE IF NOT EXISTS two_factor_recovery_codes (
    id         UUID        NOT NULL PRIMARY KEY,
    user_id    UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    code_hash  CHAR(64)    NOT NULL,
    used_at    TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS two_factor_recovery_codes_user_hash_idx
    ON two_factor_recovery_codes (user_id, code_hash);

-- Browsers that may skip the second step for a while ("remember this device").
-- The browser holds a random token; only its SHA-256 hash is kept here.
CREATE TABLE IF NOT EXISTS trusted_devices (
    id           UUID        NOT NULL PRIMARY KEY,
    user_id      UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash   CHAR(64)    NOT NULL,
    user_agent   TEXT        NOT NULL DEFAULT '',
    expires_at   TIMESTAMPTZ NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_used_at TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS trusted_devices_token_hash_idx ON trusted_devices (token_hash);
CREATE INDEX IF NOT EXISTS trusted_devices_user_id_idx ON trusted_devices (user_id);
