-- TRUE: the schedule records the payment itself on its due date. FALSE: it waits to be confirmed.
ALTER TABLE recurrings ADD COLUMN IF NOT EXISTS auto_record BOOLEAN NOT NULL DEFAULT FALSE;

CREATE INDEX IF NOT EXISTS recurrings_auto_due_idx
    ON recurrings (next_due_date) WHERE auto_record AND NOT is_paused AND deleted_at IS NULL;
