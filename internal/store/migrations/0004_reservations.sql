-- A reservation exists only until cancellation or the next demo reset.
CREATE TABLE reservations (
    id TEXT PRIMARY KEY,
    owner TEXT NOT NULL CHECK (owner <> ''),
    asset_id TEXT NOT NULL REFERENCES baseline_assets (id),
    day TEXT NOT NULL,
    session TEXT NOT NULL CHECK (session IN ('Morning', 'Afternoon')),
    ends_at TEXT NOT NULL,
    UNIQUE (asset_id, day, session)
);
CREATE INDEX owner_reservations ON reservations (owner, day, session);
CREATE INDEX equipment_reservations ON reservations (asset_id, ends_at);

-- The public key describes the slot. A new booking of that slot has the
-- same public key, but a new private key for the owner's cancel form.
CREATE VIEW reserved_sessions AS
    SELECT asset_id || '/' || day || '/' || session AS id, asset_id, day, session
    FROM reservations;

-- An older serving copy can still be accepting loans during deployment.
CREATE TRIGGER loan_without_reservation BEFORE INSERT ON loans
WHEN NEW.returned_at IS NULL AND EXISTS (
    SELECT 1 FROM reservations WHERE asset_id = NEW.asset_id AND ends_at > NEW.created_at
)
BEGIN
    SELECT RAISE(ABORT, 'equipment has a reservation');
END;
