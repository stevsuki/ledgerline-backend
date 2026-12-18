-- Ledgerline is web-only: the `/mobile` PWA preview screen is gone, so its menu
-- goes too. role_menu_permissions references menus ON DELETE CASCADE, so any
-- grant on it is removed with the row.
DELETE FROM menus WHERE id = 'b0000000-0000-0000-0000-000000000014';
