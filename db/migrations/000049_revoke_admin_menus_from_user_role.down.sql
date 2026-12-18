-- Restores the full access the "User" role had before 000049 (insecure).
INSERT INTO role_menu_permissions (role_id, menu_id, can_create, can_read, can_update, can_delete, can_approve)
SELECT '00000000-0000-0000-0000-000000000002', m.id, TRUE, TRUE, TRUE, TRUE, TRUE
FROM menus m
WHERE m.id IN (
    'b0000000-0000-0000-0000-000000000010',
    'b0000000-0000-0000-0000-000000000011',
    'b0000000-0000-0000-0000-000000000012'
  )
ON CONFLICT (role_id, menu_id) DO NOTHING;
