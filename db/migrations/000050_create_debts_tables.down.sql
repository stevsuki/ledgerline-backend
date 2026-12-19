-- Grants go with the menu: role_menu_permissions references menus ON DELETE CASCADE.
DELETE FROM menus WHERE id = 'b0000000-0000-0000-0000-000000000016';

DROP VIEW IF EXISTS debt_wallet_movements;
DROP TABLE IF EXISTS debt_payments;
DROP TABLE IF EXISTS debts;
