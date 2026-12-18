-- Money is documented as "the currency's smallest unit", but the web client
-- sent whole dollars and dropped the cents, so $12.50 was stored as 13 and read
-- back by the audit log as $0.13. The client now sends cents; every figure
-- already stored in dollars is brought to the same unit. Rupiah has no cents
-- and is left alone.
UPDATE wallets
SET balance = balance * 100, credit_limit = credit_limit * 100
WHERE currency IN ('USD', 'SGD');

UPDATE transactions SET amount = amount * 100 WHERE currency IN ('USD', 'SGD');
UPDATE recurrings SET amount = amount * 100 WHERE currency IN ('USD', 'SGD');
UPDATE budgets SET monthly_limit = monthly_limit * 100 WHERE currency IN ('USD', 'SGD');

UPDATE goal_contributions c
SET amount = c.amount * 100
FROM goals g
WHERE g.id = c.goal_id AND g.currency IN ('USD', 'SGD');
UPDATE goals SET target_amount = target_amount * 100 WHERE currency IN ('USD', 'SGD');

UPDATE shared_budget_entries e
SET amount = e.amount * 100
FROM shared_budgets b
WHERE b.id = e.shared_budget_id AND b.currency IN ('USD', 'SGD');
UPDATE shared_budget_categories c
SET monthly_limit = c.monthly_limit * 100
FROM shared_budgets b
WHERE b.id = c.shared_budget_id AND b.currency IN ('USD', 'SGD');
