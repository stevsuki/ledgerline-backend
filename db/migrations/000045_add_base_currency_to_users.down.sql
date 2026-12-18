ALTER TABLE users DROP CONSTRAINT IF EXISTS users_base_currency_check;
ALTER TABLE users DROP COLUMN IF EXISTS base_currency;
