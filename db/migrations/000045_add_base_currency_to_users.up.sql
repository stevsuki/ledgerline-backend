-- The one currency an account's headline totals are stated in. Everything held
-- in another is reported beside them, never converted.
ALTER TABLE users ADD COLUMN IF NOT EXISTS base_currency VARCHAR(3) NOT NULL DEFAULT 'IDR';

ALTER TABLE users DROP CONSTRAINT IF EXISTS users_base_currency_check;
ALTER TABLE users ADD CONSTRAINT users_base_currency_check CHECK (base_currency IN ('IDR', 'USD', 'SGD'));
