-- Whole dollars again. Cents recorded since are rounded away, and a figure
-- under a dollar is held at one so the "not zero" checks still pass.
UPDATE wallets
SET balance = ROUND(balance / 100.0), credit_limit = ROUND(credit_limit / 100.0)
WHERE currency IN ('USD', 'SGD');

UPDATE transactions SET amount = SIGN(amount) * GREATEST(1, ROUND(ABS(amount) / 100.0))
WHERE currency IN ('USD', 'SGD');
UPDATE recurrings SET amount = GREATEST(1, ROUND(amount / 100.0)) WHERE currency IN ('USD', 'SGD');
UPDATE budgets SET monthly_limit = GREATEST(1, ROUND(monthly_limit / 100.0)) WHERE currency IN ('USD', 'SGD');

UPDATE goal_contributions c
SET amount = SIGN(c.amount) * GREATEST(1, ROUND(ABS(c.amount) / 100.0))
FROM goals g
WHERE g.id = c.goal_id AND g.currency IN ('USD', 'SGD');
UPDATE goals SET target_amount = GREATEST(1, ROUND(target_amount / 100.0)) WHERE currency IN ('USD', 'SGD');

UPDATE shared_budget_entries e
SET amount = GREATEST(1, ROUND(e.amount / 100.0))
FROM shared_budgets b
WHERE b.id = e.shared_budget_id AND b.currency IN ('USD', 'SGD');
UPDATE shared_budget_categories c
SET monthly_limit = GREATEST(1, ROUND(c.monthly_limit / 100.0))
FROM shared_budgets b
WHERE b.id = c.shared_budget_id AND b.currency IN ('USD', 'SGD');
