-- Club mail reads this view directly, newest booking first. An id is
-- allocated before the write lock, so order by insertion within this
-- shared visit. Keep the same four public fields for older readers.
-- The catalogue explicitly orders its results by sailing time.
DROP VIEW reserved_sessions;
CREATE VIEW reserved_sessions AS
    SELECT asset_id || '/' || day || '/' || session AS id, asset_id, day, session
    FROM reservations
    ORDER BY reservations.rowid DESC;
