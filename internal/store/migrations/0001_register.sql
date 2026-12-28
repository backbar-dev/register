CREATE TABLE assets (
    id TEXT PRIMARY KEY,
    code TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    category_id TEXT NOT NULL,
    location_id TEXT NOT NULL,
    condition TEXT NOT NULL CHECK (condition IN ('Good', 'Fair', 'Needs attention', '')),
    notes TEXT NOT NULL,
    retired INTEGER NOT NULL DEFAULT 0 CHECK (retired IN (0, 1)),
    photo BLOB
);
CREATE TABLE categories (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL COLLATE NOCASE UNIQUE
);
CREATE TABLE locations (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL COLLATE NOCASE UNIQUE
);
CREATE TABLE loans (
    id TEXT PRIMARY KEY,
    asset_id TEXT NOT NULL,
    borrower TEXT NOT NULL,
    recorded_by TEXT NOT NULL,
    notes TEXT NOT NULL,
    created_at TEXT NOT NULL,
    due_at TEXT NOT NULL CHECK (due_at > created_at),
    returned_at TEXT CHECK (returned_at IS NULL OR returned_at >= created_at)
);
CREATE UNIQUE INDEX one_open_loan ON loans (asset_id) WHERE returned_at IS NULL;
CREATE INDEX loans_borrower ON loans (borrower, created_at DESC);
CREATE INDEX loans_recent ON loans (created_at DESC);
CREATE INDEX loans_overdue ON loans (due_at) WHERE returned_at IS NULL;

CREATE TRIGGER active_loan_needs_asset BEFORE INSERT ON loans
WHEN EXISTS (SELECT 1 FROM assets WHERE id = NEW.asset_id AND retired = 1)
BEGIN
    SELECT RAISE(ABORT, 'asset is retired');
END;
CREATE TRIGGER retire_asset_without_loan BEFORE UPDATE OF retired ON assets
WHEN NEW.retired = 1 AND EXISTS (SELECT 1 FROM loans WHERE asset_id = NEW.id AND returned_at IS NULL)
BEGIN
    SELECT RAISE(ABORT, 'asset has an open loan');
END;
CREATE TRIGGER insert_retired_asset_without_loan BEFORE INSERT ON assets
WHEN NEW.retired = 1 AND EXISTS (SELECT 1 FROM loans WHERE asset_id = NEW.id AND returned_at IS NULL)
BEGIN
    SELECT RAISE(ABORT, 'asset has an open loan');
END;
CREATE TRIGGER loan_identity_immutable BEFORE UPDATE OF asset_id, borrower, recorded_by ON loans
WHEN NEW.asset_id <> OLD.asset_id OR NEW.borrower <> OLD.borrower OR NEW.recorded_by <> OLD.recorded_by
BEGIN
    SELECT RAISE(ABORT, 'loan identity is immutable');
END;

CREATE TABLE faults (
    id TEXT PRIMARY KEY,
    asset_id TEXT NOT NULL,
    reporter TEXT NOT NULL,
    details TEXT NOT NULL,
    photo BLOB,
    created_at TEXT NOT NULL
);
CREATE INDEX faults_reporter ON faults (reporter, created_at DESC);
CREATE INDEX faults_recent ON faults (created_at DESC);

CREATE TABLE inspections (
    id TEXT PRIMARY KEY,
    asset_id TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('Inspection', 'Maintenance')),
    condition TEXT NOT NULL CHECK (condition IN ('Good', 'Fair', 'Needs attention')),
    details TEXT NOT NULL,
    occurred_at TEXT NOT NULL
);
CREATE INDEX inspections_asset ON inspections (asset_id, occurred_at DESC);

CREATE TABLE availability (
    id TEXT PRIMARY KEY
);
CREATE TRIGGER show_asset_on_loan AFTER INSERT ON loans
WHEN NEW.returned_at IS NULL
BEGIN
    INSERT INTO availability (id) VALUES (NEW.asset_id);
END;
CREATE TRIGGER show_asset_returned AFTER UPDATE OF returned_at ON loans
WHEN NEW.returned_at IS NOT NULL
BEGIN
    DELETE FROM availability WHERE id = NEW.asset_id;
END;

CREATE TABLE equipment_condition (
    id TEXT PRIMARY KEY,
    condition TEXT NOT NULL CHECK (condition IN ('Good', 'Fair', 'Needs attention')),
    occurred_at TEXT NOT NULL
);
CREATE TRIGGER record_current_condition AFTER INSERT ON inspections
BEGIN
    INSERT INTO equipment_condition (id, condition, occurred_at)
    SELECT asset_id, condition, occurred_at FROM inspections
    WHERE asset_id = NEW.asset_id ORDER BY occurred_at DESC, id DESC LIMIT 1
    ON CONFLICT(id) DO UPDATE SET condition = excluded.condition, occurred_at = excluded.occurred_at;
END;
CREATE TRIGGER revise_current_condition AFTER UPDATE OF condition, occurred_at ON inspections
BEGIN
    INSERT INTO equipment_condition (id, condition, occurred_at)
    SELECT asset_id, condition, occurred_at FROM inspections
    WHERE asset_id = NEW.asset_id ORDER BY occurred_at DESC, id DESC LIMIT 1
    ON CONFLICT(id) DO UPDATE SET condition = excluded.condition, occurred_at = excluded.occurred_at;
END;
