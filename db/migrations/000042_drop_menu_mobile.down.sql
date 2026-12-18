-- Restores the menu row as 000008 seeded it. Grants removed by the up
-- migration are not restored.
INSERT INTO menus (id, parent_id, code, name, path, icon, sort_order) VALUES
    ('b0000000-0000-0000-0000-000000000014', 'a0000000-0000-0000-0000-000000000005', 'mobile', 'Mobile', NULL, 'phone', 2)
ON CONFLICT (id) DO NOTHING;
