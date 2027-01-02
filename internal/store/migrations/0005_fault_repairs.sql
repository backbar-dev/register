-- Only work explicitly recorded from a report closes it. Older writers can
-- still add ordinary reports and maintenance with their original row shapes.
CREATE TABLE fault_repairs (
    id TEXT PRIMARY KEY NOT NULL REFERENCES inspections(id),
    fault_id TEXT NOT NULL UNIQUE REFERENCES faults(id),
    recorded_at TEXT NOT NULL
);

CREATE TRIGGER repair_matches_report BEFORE INSERT ON fault_repairs
WHEN NOT EXISTS (
    SELECT 1 FROM faults JOIN inspections ON inspections.asset_id = faults.asset_id
    WHERE faults.id = NEW.fault_id AND inspections.id = NEW.id
        AND inspections.kind = 'Maintenance'
)
BEGIN
    SELECT RAISE(ABORT, 'repair must be maintenance on the reported equipment');
END;

-- A correction can change findings and dates, but cannot turn a completed
-- repair into an inspection. This also applies while an older copy serves.
CREATE TRIGGER keep_repair_type BEFORE UPDATE OF kind, asset_id ON inspections
WHEN (NEW.kind <> 'Maintenance' OR NEW.asset_id <> OLD.asset_id)
    AND EXISTS (SELECT 1 FROM fault_repairs WHERE id = OLD.id)
BEGIN
    SELECT RAISE(ABORT, 'a repair must remain maintenance');
END;
