-- The default "User" role (given to every new account) must not manage users,
-- roles or read everyone's audit log: that let any account grant itself admin.
DELETE FROM role_menu_permissions
WHERE role_id = '00000000-0000-0000-0000-000000000002'
  AND menu_id IN (
    'b0000000-0000-0000-0000-000000000010', -- users
    'b0000000-0000-0000-0000-000000000011', -- roles
    'b0000000-0000-0000-0000-000000000012'  -- audit
  );
