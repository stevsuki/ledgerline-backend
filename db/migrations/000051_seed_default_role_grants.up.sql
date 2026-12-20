-- A fresh database had the roles and the menus but no grant between them, so every
-- account, admin included, was refused everywhere. Only a role without any grant is
-- filled in: one that somebody has already configured keeps exactly what it has.

-- Admin reaches every screen.
INSERT INTO role_menu_permissions (role_id, menu_id, can_create, can_read, can_update, can_delete, can_approve)
SELECT '00000000-0000-0000-0000-000000000001', id, TRUE, TRUE, TRUE, TRUE, TRUE
FROM menus
WHERE parent_id IS NOT NULL
  AND NOT EXISTS (
    SELECT 1 FROM role_menu_permissions WHERE role_id = '00000000-0000-0000-0000-000000000001'
  );

-- User, the role of every new account, reaches its own money but not the access screens.
INSERT INTO role_menu_permissions (role_id, menu_id, can_create, can_read, can_update, can_delete, can_approve)
SELECT '00000000-0000-0000-0000-000000000002', id, TRUE, TRUE, TRUE, TRUE, FALSE
FROM menus
WHERE parent_id IS NOT NULL
  AND code NOT IN ('users', 'roles', 'audit')
  AND NOT EXISTS (
    SELECT 1 FROM role_menu_permissions WHERE role_id = '00000000-0000-0000-0000-000000000002'
  );
