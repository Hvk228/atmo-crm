-- Intentionally retain the additive stage-1 schema and all populated categories.
-- Dropping the new category keys/check/bootstrap would invalidate live jobs and
-- custom statuses. Downgrading application code is safe because old keys/IDs
-- remain, but this data migration is forward-only. Restore from an explicit
-- pre-upgrade backup only when a true schema rollback is required.
SELECT 1;
