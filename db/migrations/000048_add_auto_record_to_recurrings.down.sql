DROP INDEX IF EXISTS recurrings_auto_due_idx;
ALTER TABLE recurrings DROP COLUMN IF EXISTS auto_record;
