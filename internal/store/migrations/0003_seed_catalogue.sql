CREATE TABLE baseline_categories (id TEXT PRIMARY KEY, name TEXT NOT NULL);
CREATE TABLE baseline_locations (id TEXT PRIMARY KEY, name TEXT NOT NULL);
CREATE TABLE baseline_assets (
    id TEXT PRIMARY KEY,
    code TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    category_id TEXT NOT NULL REFERENCES baseline_categories (id),
    location_id TEXT NOT NULL REFERENCES baseline_locations (id),
    condition TEXT NOT NULL,
    notes TEXT NOT NULL,
    retired INTEGER NOT NULL
);
CREATE TABLE baseline_inspections (
    id TEXT PRIMARY KEY,
    asset_id TEXT NOT NULL REFERENCES baseline_assets (id),
    kind TEXT NOT NULL,
    condition TEXT NOT NULL,
    details TEXT NOT NULL,
    occurred_at TEXT NOT NULL
);
CREATE INDEX baseline_inspections_asset ON baseline_inspections (asset_id, occurred_at DESC);

INSERT INTO baseline_categories VALUES
    ('dinghy', 'Dinghy'),
    ('keelboat', 'Keelboat'),
    ('rescue', 'Rescue boat'),
    ('sail', 'Sail'),
    ('safety', 'Safety'),
    ('race', 'Race equipment'),
    ('shore', 'Shore');

CREATE TRIGGER baseline_categories_no_insert BEFORE INSERT ON baseline_categories
BEGIN
    SELECT RAISE(ABORT, 'the seed catalogue is immutable');
END;
CREATE TRIGGER baseline_categories_no_update BEFORE UPDATE ON baseline_categories
BEGIN
    SELECT RAISE(ABORT, 'the seed catalogue is immutable');
END;
CREATE TRIGGER baseline_categories_no_delete BEFORE DELETE ON baseline_categories
BEGIN
    SELECT RAISE(ABORT, 'the seed catalogue is immutable');
END;

INSERT INTO baseline_locations VALUES
    ('shed', 'Boat shed'),
    ('mooring', 'Mooring 3'),
    ('trailer-a', 'Ramp trailer A'),
    ('trailer-b', 'Ramp trailer B'),
    ('loft', 'Sail loft'),
    ('changing', 'Changing room'),
    ('race-box', 'Race box'),
    ('ramp', 'Ramp');

CREATE TRIGGER baseline_locations_no_insert BEFORE INSERT ON baseline_locations
BEGIN
    SELECT RAISE(ABORT, 'the seed catalogue is immutable');
END;
CREATE TRIGGER baseline_locations_no_update BEFORE UPDATE ON baseline_locations
BEGIN
    SELECT RAISE(ABORT, 'the seed catalogue is immutable');
END;
CREATE TRIGGER baseline_locations_no_delete BEFORE DELETE ON baseline_locations
BEGIN
    SELECT RAISE(ABORT, 'the seed catalogue is immutable');
END;

INSERT INTO baseline_assets VALUES
    ('SBSC-DGY-001', 'SBSC-DGY-001', 'Single-handed training dinghy 1', 'dinghy', 'shed', 'Good', 'Rack 1. Bookable by assessed members.', 0),
    ('SBSC-DGY-002', 'SBSC-DGY-002', 'Single-handed training dinghy 2', 'dinghy', 'shed', 'Good', 'Rack 2. Bookable by assessed members.', 0),
    ('SBSC-DGY-003', 'SBSC-DGY-003', 'Single-handed training dinghy 3', 'dinghy', 'shed', 'Good', 'Rack 3. Bookable by assessed members.', 0),
    ('SBSC-DGY-004', 'SBSC-DGY-004', 'Single-handed training dinghy 4', 'dinghy', 'shed', 'Good', 'Rack 4. Bookable by assessed members.', 0),
    ('SBSC-DGY-005', 'SBSC-DGY-005', 'Single-handed training dinghy 5', 'dinghy', 'shed', 'Good', 'Rack 5. Bookable by assessed members.', 0),
    ('SBSC-DGY-006', 'SBSC-DGY-006', 'Single-handed training dinghy 6', 'dinghy', 'shed', 'Needs attention', 'Rack 6. Soft spot in the foredeck.', 0),
    ('SBSC-DGY-011', 'SBSC-DGY-011', 'Two-person training dinghy 1', 'dinghy', 'shed', 'Good', 'Rack 7. Used for Learn to Sail on Sundays.', 0),
    ('SBSC-DGY-012', 'SBSC-DGY-012', 'Two-person training dinghy 2', 'dinghy', 'shed', 'Good', 'Rack 8. Used for Learn to Sail on Sundays.', 0),
    ('SBSC-DGY-013', 'SBSC-DGY-013', 'Two-person training dinghy 3', 'dinghy', 'shed', 'Good', 'Rack 9. Used for Learn to Sail on Sundays.', 0),
    ('SBSC-DGY-014', 'SBSC-DGY-014', 'Two-person training dinghy 4', 'dinghy', 'shed', 'Good', 'Rack 10. Used for Learn to Sail on Sundays.', 0),
    ('SBSC-KEL-001', 'SBSC-KEL-001', 'Southerly', 'keelboat', 'mooring', 'Fair', 'Due for antifouling. Skippers need the keelboat endorsement.', 0),
    ('SBSC-RIB-001', 'SBSC-RIB-001', 'Sandbar', 'rescue', 'trailer-a', 'Good', 'The engine is serviced each September.', 0),
    ('SBSC-RIB-002', 'SBSC-RIB-002', 'Ebb', 'rescue', 'trailer-b', 'Good', 'The club purchased this rescue boat in 2011.', 0),
    ('SBSC-SAI-001', 'SBSC-SAI-001', 'Training sail 1', 'sail', 'loft', 'Good', 'Issued with the training dinghies.', 0),
    ('SBSC-SAI-002', 'SBSC-SAI-002', 'Training sail 2', 'sail', 'loft', 'Good', 'Issued with the training dinghies.', 0),
    ('SBSC-SAI-003', 'SBSC-SAI-003', 'Training sail 3', 'sail', 'loft', 'Good', 'Issued with the training dinghies.', 0),
    ('SBSC-SAI-004', 'SBSC-SAI-004', 'Training sail 4', 'sail', 'loft', 'Good', 'Issued with the training dinghies.', 0),
    ('SBSC-SAI-005', 'SBSC-SAI-005', 'Training sail 5', 'sail', 'loft', 'Good', 'Issued with the training dinghies.', 0),
    ('SBSC-SAI-006', 'SBSC-SAI-006', 'Training sail 6', 'sail', 'loft', 'Good', 'Issued with the training dinghies.', 0),
    ('SBSC-SAI-007', 'SBSC-SAI-007', 'Training sail 7', 'sail', 'loft', 'Fair', 'Issued with the training dinghies.', 0),
    ('SBSC-SAI-008', 'SBSC-SAI-008', 'Training sail 8', 'sail', 'loft', 'Fair', 'Issued with the training dinghies.', 0),
    ('SBSC-SAI-009', 'SBSC-SAI-009', 'Training sail 9', 'sail', 'loft', 'Fair', 'Issued with the training dinghies.', 1),
    ('SBSC-SAI-010', 'SBSC-SAI-010', 'Training sail 10', 'sail', 'loft', 'Fair', 'Issued with the training dinghies.', 1),
    ('SBSC-LIF-001', 'SBSC-LIF-001', 'Buoyancy aid 1', 'safety', 'changing', 'Good', 'Small. Lent free to course participants.', 0),
    ('SBSC-LIF-002', 'SBSC-LIF-002', 'Buoyancy aid 2', 'safety', 'changing', 'Good', 'Small. Lent free to course participants.', 0),
    ('SBSC-LIF-003', 'SBSC-LIF-003', 'Buoyancy aid 3', 'safety', 'changing', 'Good', 'Small. Lent free to course participants.', 0),
    ('SBSC-LIF-004', 'SBSC-LIF-004', 'Buoyancy aid 4', 'safety', 'changing', 'Good', 'Small. Lent free to course participants.', 0),
    ('SBSC-LIF-005', 'SBSC-LIF-005', 'Buoyancy aid 5', 'safety', 'changing', 'Good', 'Small. Lent free to course participants.', 0),
    ('SBSC-LIF-006', 'SBSC-LIF-006', 'Buoyancy aid 6', 'safety', 'changing', 'Good', 'Small. Lent free to course participants.', 0),
    ('SBSC-LIF-007', 'SBSC-LIF-007', 'Buoyancy aid 7', 'safety', 'changing', 'Good', 'Small. Lent free to course participants.', 0),
    ('SBSC-LIF-008', 'SBSC-LIF-008', 'Buoyancy aid 8', 'safety', 'changing', 'Good', 'Small. Lent free to course participants.', 0),
    ('SBSC-LIF-009', 'SBSC-LIF-009', 'Buoyancy aid 9', 'safety', 'changing', 'Good', 'Small. Lent free to course participants.', 0),
    ('SBSC-LIF-010', 'SBSC-LIF-010', 'Buoyancy aid 10', 'safety', 'changing', 'Good', 'Small. Lent free to course participants.', 0),
    ('SBSC-LIF-011', 'SBSC-LIF-011', 'Buoyancy aid 11', 'safety', 'changing', 'Good', 'Medium. Lent free to course participants.', 0),
    ('SBSC-LIF-012', 'SBSC-LIF-012', 'Buoyancy aid 12', 'safety', 'changing', 'Good', 'Medium. Lent free to course participants.', 0),
    ('SBSC-LIF-013', 'SBSC-LIF-013', 'Buoyancy aid 13', 'safety', 'changing', 'Good', 'Medium. Lent free to course participants.', 0),
    ('SBSC-LIF-014', 'SBSC-LIF-014', 'Buoyancy aid 14', 'safety', 'changing', 'Good', 'Medium. Lent free to course participants.', 0),
    ('SBSC-LIF-015', 'SBSC-LIF-015', 'Buoyancy aid 15', 'safety', 'changing', 'Good', 'Medium. Lent free to course participants.', 0),
    ('SBSC-LIF-016', 'SBSC-LIF-016', 'Buoyancy aid 16', 'safety', 'changing', 'Good', 'Medium. Lent free to course participants.', 0),
    ('SBSC-LIF-017', 'SBSC-LIF-017', 'Buoyancy aid 17', 'safety', 'changing', 'Good', 'Medium. Lent free to course participants.', 0),
    ('SBSC-LIF-018', 'SBSC-LIF-018', 'Buoyancy aid 18', 'safety', 'changing', 'Good', 'Medium. Lent free to course participants.', 0),
    ('SBSC-LIF-019', 'SBSC-LIF-019', 'Buoyancy aid 19', 'safety', 'changing', 'Good', 'Medium. Lent free to course participants.', 0),
    ('SBSC-LIF-020', 'SBSC-LIF-020', 'Buoyancy aid 20', 'safety', 'changing', 'Good', 'Medium. Lent free to course participants.', 0),
    ('SBSC-LIF-021', 'SBSC-LIF-021', 'Buoyancy aid 21', 'safety', 'changing', 'Good', 'Large. Lent free to course participants.', 0),
    ('SBSC-LIF-022', 'SBSC-LIF-022', 'Buoyancy aid 22', 'safety', 'changing', 'Good', 'Large. Lent free to course participants.', 0),
    ('SBSC-LIF-023', 'SBSC-LIF-023', 'Buoyancy aid 23', 'safety', 'changing', 'Good', 'Large. Lent free to course participants.', 0),
    ('SBSC-LIF-024', 'SBSC-LIF-024', 'Buoyancy aid 24', 'safety', 'changing', 'Good', 'Large. Lent free to course participants.', 0),
    ('SBSC-LIF-025', 'SBSC-LIF-025', 'Buoyancy aid 25', 'safety', 'changing', 'Good', 'Large. Lent free to course participants.', 0),
    ('SBSC-LIF-026', 'SBSC-LIF-026', 'Buoyancy aid 26', 'safety', 'changing', 'Good', 'Large. Lent free to course participants.', 0),
    ('SBSC-LIF-027', 'SBSC-LIF-027', 'Buoyancy aid 27', 'safety', 'changing', 'Good', 'Large. Lent free to course participants.', 0),
    ('SBSC-LIF-028', 'SBSC-LIF-028', 'Buoyancy aid 28', 'safety', 'changing', 'Good', 'Large. Lent free to course participants.', 0),
    ('SBSC-LIF-029', 'SBSC-LIF-029', 'Buoyancy aid 29', 'safety', 'changing', 'Good', 'Large. Lent free to course participants.', 0),
    ('SBSC-LIF-030', 'SBSC-LIF-030', 'Buoyancy aid 30', 'safety', 'changing', 'Good', 'Large. Lent free to course participants.', 0),
    ('SBSC-LIF-031', 'SBSC-LIF-031', 'Buoyancy aid 31', 'safety', 'changing', 'Good', 'Extra large. Lent free to course participants.', 0),
    ('SBSC-LIF-032', 'SBSC-LIF-032', 'Buoyancy aid 32', 'safety', 'changing', 'Good', 'Extra large. Lent free to course participants.', 0),
    ('SBSC-LIF-033', 'SBSC-LIF-033', 'Buoyancy aid 33', 'safety', 'changing', 'Good', 'Extra large. Lent free to course participants.', 0),
    ('SBSC-LIF-034', 'SBSC-LIF-034', 'Buoyancy aid 34', 'safety', 'changing', 'Good', 'Extra large. Lent free to course participants.', 0),
    ('SBSC-LIF-035', 'SBSC-LIF-035', 'Buoyancy aid 35', 'safety', 'changing', 'Good', 'Extra large. Lent free to course participants.', 0),
    ('SBSC-LIF-036', 'SBSC-LIF-036', 'Buoyancy aid 36', 'safety', 'changing', 'Good', 'Extra large. Lent free to course participants.', 0),
    ('SBSC-LIF-037', 'SBSC-LIF-037', 'Buoyancy aid 37', 'safety', 'changing', 'Good', 'Extra large. Lent free to course participants.', 0),
    ('SBSC-LIF-038', 'SBSC-LIF-038', 'Buoyancy aid 38', 'safety', 'changing', 'Good', 'Extra large. Lent free to course participants.', 0),
    ('SBSC-LIF-039', 'SBSC-LIF-039', 'Buoyancy aid 39', 'safety', 'changing', 'Good', 'Extra large. Lent free to course participants.', 0),
    ('SBSC-LIF-040', 'SBSC-LIF-040', 'Buoyancy aid 40', 'safety', 'changing', 'Good', 'Extra large. Lent free to course participants.', 0),
    ('SBSC-RAD-001', 'SBSC-RAD-001', 'Handheld marine radio 1', 'safety', 'race-box', 'Good', 'Signed out to race officers and rescue crews.', 0),
    ('SBSC-RAD-002', 'SBSC-RAD-002', 'Handheld marine radio 2', 'safety', 'race-box', 'Good', 'Signed out to race officers and rescue crews.', 0),
    ('SBSC-RAD-003', 'SBSC-RAD-003', 'Handheld marine radio 3', 'safety', 'race-box', 'Good', 'Signed out to race officers and rescue crews.', 0),
    ('SBSC-RAD-004', 'SBSC-RAD-004', 'Handheld marine radio 4', 'safety', 'race-box', 'Good', 'Signed out to race officers and rescue crews.', 0),
    ('SBSC-MRK-001', 'SBSC-MRK-001', 'Inflatable racing mark 1', 'race', 'race-box', 'Good', 'Laid for Saturday racing.', 0),
    ('SBSC-MRK-002', 'SBSC-MRK-002', 'Inflatable racing mark 2', 'race', 'race-box', 'Good', 'Laid for Saturday racing.', 0),
    ('SBSC-MRK-003', 'SBSC-MRK-003', 'Inflatable racing mark 3', 'race', 'race-box', 'Good', 'Laid for Saturday racing.', 0),
    ('SBSC-MRK-004', 'SBSC-MRK-004', 'Inflatable racing mark 4', 'race', 'race-box', 'Good', 'Laid for Saturday racing.', 0),
    ('SBSC-MRK-005', 'SBSC-MRK-005', 'Inflatable racing mark 5', 'race', 'race-box', 'Good', 'Laid for Saturday racing.', 0),
    ('SBSC-MRK-006', 'SBSC-MRK-006', 'Inflatable racing mark 6', 'race', 'race-box', 'Needs attention', 'A valve is leaking.', 0),
    ('SBSC-TRL-001', 'SBSC-TRL-001', 'Launching trolley 1', 'shore', 'ramp', 'Good', 'Kept beside the ramp.', 0),
    ('SBSC-TRL-002', 'SBSC-TRL-002', 'Launching trolley 2', 'shore', 'ramp', 'Good', 'Kept beside the ramp.', 0),
    ('SBSC-TRL-003', 'SBSC-TRL-003', 'Launching trolley 3', 'shore', 'ramp', 'Needs attention', 'One wheel has seized.', 0);

CREATE TRIGGER baseline_assets_no_insert BEFORE INSERT ON baseline_assets
BEGIN
    SELECT RAISE(ABORT, 'the seed catalogue is immutable');
END;
CREATE TRIGGER baseline_assets_no_update BEFORE UPDATE ON baseline_assets
BEGIN
    SELECT RAISE(ABORT, 'the seed catalogue is immutable');
END;
CREATE TRIGGER baseline_assets_no_delete BEFORE DELETE ON baseline_assets
BEGIN
    SELECT RAISE(ABORT, 'the seed catalogue is immutable');
END;

INSERT INTO baseline_inspections VALUES
    ('seed-SBSC-DGY-001', 'SBSC-DGY-001', 'Inspection', 'Good', 'The hull and rig were checked before the season opened.', '2026-09-13T01:00:00Z'),
    ('seed-2025-SBSC-DGY-001', 'SBSC-DGY-001', 'Inspection', 'Good', 'The pre-season equipment checks were completed.', '2025-09-14T01:00:00Z'),
    ('seed-SBSC-DGY-002', 'SBSC-DGY-002', 'Inspection', 'Good', 'The hull and rig were checked before the season opened.', '2026-09-13T01:00:00Z'),
    ('seed-2025-SBSC-DGY-002', 'SBSC-DGY-002', 'Inspection', 'Good', 'The pre-season equipment checks were completed.', '2025-09-14T01:00:00Z'),
    ('seed-SBSC-DGY-003', 'SBSC-DGY-003', 'Inspection', 'Good', 'The hull and rig were checked before the season opened.', '2026-09-13T01:00:00Z'),
    ('seed-2025-SBSC-DGY-003', 'SBSC-DGY-003', 'Inspection', 'Good', 'The pre-season equipment checks were completed.', '2025-09-14T01:00:00Z'),
    ('seed-SBSC-DGY-004', 'SBSC-DGY-004', 'Inspection', 'Good', 'The hull and rig were checked before the season opened.', '2026-09-13T01:00:00Z'),
    ('seed-2025-SBSC-DGY-004', 'SBSC-DGY-004', 'Inspection', 'Good', 'The pre-season equipment checks were completed.', '2025-09-14T01:00:00Z'),
    ('seed-SBSC-DGY-005', 'SBSC-DGY-005', 'Inspection', 'Good', 'The hull and rig were checked before the season opened.', '2026-09-13T01:00:00Z'),
    ('seed-2025-SBSC-DGY-005', 'SBSC-DGY-005', 'Inspection', 'Good', 'The pre-season equipment checks were completed.', '2025-09-14T01:00:00Z'),
    ('seed-SBSC-DGY-006', 'SBSC-DGY-006', 'Inspection', 'Needs attention', 'A soft spot in the foredeck needs inspection.', '2026-09-13T01:00:00Z'),
    ('seed-2025-SBSC-DGY-006', 'SBSC-DGY-006', 'Inspection', 'Good', 'The pre-season equipment checks were completed.', '2025-09-14T01:00:00Z'),
    ('seed-SBSC-DGY-011', 'SBSC-DGY-011', 'Inspection', 'Good', 'The hull and rig were checked before the season opened.', '2026-09-13T01:00:00Z'),
    ('seed-2025-SBSC-DGY-011', 'SBSC-DGY-011', 'Inspection', 'Good', 'The pre-season equipment checks were completed.', '2025-09-14T01:00:00Z'),
    ('seed-SBSC-DGY-012', 'SBSC-DGY-012', 'Inspection', 'Good', 'The hull and rig were checked before the season opened.', '2026-09-13T01:00:00Z'),
    ('seed-2025-SBSC-DGY-012', 'SBSC-DGY-012', 'Inspection', 'Good', 'The pre-season equipment checks were completed.', '2025-09-14T01:00:00Z'),
    ('seed-SBSC-DGY-013', 'SBSC-DGY-013', 'Inspection', 'Good', 'The hull and rig were checked before the season opened.', '2026-09-13T01:00:00Z'),
    ('seed-2025-SBSC-DGY-013', 'SBSC-DGY-013', 'Inspection', 'Good', 'The pre-season equipment checks were completed.', '2025-09-14T01:00:00Z'),
    ('seed-SBSC-DGY-014', 'SBSC-DGY-014', 'Inspection', 'Good', 'The hull and rig were checked before the season opened.', '2026-09-13T01:00:00Z'),
    ('seed-2025-SBSC-DGY-014', 'SBSC-DGY-014', 'Inspection', 'Good', 'The pre-season equipment checks were completed.', '2025-09-14T01:00:00Z'),
    ('seed-SBSC-KEL-001', 'SBSC-KEL-001', 'Inspection', 'Fair', 'The fitting and rig checks were completed. Antifouling is due.', '2026-09-13T01:00:00Z'),
    ('seed-2025-SBSC-KEL-001', 'SBSC-KEL-001', 'Inspection', 'Good', 'The pre-season equipment checks were completed.', '2025-09-14T01:00:00Z'),
    ('seed-SBSC-RIB-001', 'SBSC-RIB-001', 'Inspection', 'Good', 'The engine, fuel line and safety equipment were checked.', '2026-09-13T01:00:00Z'),
    ('seed-2025-SBSC-RIB-001', 'SBSC-RIB-001', 'Inspection', 'Good', 'The pre-season equipment checks were completed.', '2025-09-14T01:00:00Z'),
    ('seed-SBSC-RIB-002', 'SBSC-RIB-002', 'Inspection', 'Good', 'The engine, fuel line and safety equipment were checked.', '2026-09-13T01:00:00Z'),
    ('seed-2025-SBSC-RIB-002', 'SBSC-RIB-002', 'Inspection', 'Good', 'The pre-season equipment checks were completed.', '2025-09-14T01:00:00Z'),
    ('seed-SBSC-LIF-001', 'SBSC-LIF-001', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-002', 'SBSC-LIF-002', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-003', 'SBSC-LIF-003', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-004', 'SBSC-LIF-004', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-005', 'SBSC-LIF-005', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-006', 'SBSC-LIF-006', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-007', 'SBSC-LIF-007', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-008', 'SBSC-LIF-008', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-009', 'SBSC-LIF-009', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-010', 'SBSC-LIF-010', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-011', 'SBSC-LIF-011', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-012', 'SBSC-LIF-012', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-013', 'SBSC-LIF-013', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-014', 'SBSC-LIF-014', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-015', 'SBSC-LIF-015', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-016', 'SBSC-LIF-016', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-017', 'SBSC-LIF-017', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-018', 'SBSC-LIF-018', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-019', 'SBSC-LIF-019', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-020', 'SBSC-LIF-020', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-021', 'SBSC-LIF-021', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-022', 'SBSC-LIF-022', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-023', 'SBSC-LIF-023', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-024', 'SBSC-LIF-024', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-025', 'SBSC-LIF-025', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-026', 'SBSC-LIF-026', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-027', 'SBSC-LIF-027', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-028', 'SBSC-LIF-028', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-029', 'SBSC-LIF-029', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-030', 'SBSC-LIF-030', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-031', 'SBSC-LIF-031', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-032', 'SBSC-LIF-032', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-033', 'SBSC-LIF-033', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-034', 'SBSC-LIF-034', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-035', 'SBSC-LIF-035', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-036', 'SBSC-LIF-036', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-037', 'SBSC-LIF-037', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-038', 'SBSC-LIF-038', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-039', 'SBSC-LIF-039', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-SBSC-LIF-040', 'SBSC-LIF-040', 'Inspection', 'Good', 'The straps, buckles and flotation were checked.', '2026-09-13T01:00:00Z'),
    ('seed-engine-1', 'SBSC-RIB-001', 'Maintenance', 'Good', 'Sandbar received its annual engine service.', '2026-09-06T00:30:00Z'),
    ('seed-engine-2', 'SBSC-RIB-002', 'Maintenance', 'Good', 'Ebb received its annual engine service.', '2026-09-06T00:30:00Z');

CREATE TRIGGER baseline_inspections_no_insert BEFORE INSERT ON baseline_inspections
BEGIN
    SELECT RAISE(ABORT, 'the seed catalogue is immutable');
END;
CREATE TRIGGER baseline_inspections_no_update BEFORE UPDATE ON baseline_inspections
BEGIN
    SELECT RAISE(ABORT, 'the seed catalogue is immutable');
END;
CREATE TRIGGER baseline_inspections_no_delete BEFORE DELETE ON baseline_inspections
BEGIN
    SELECT RAISE(ABORT, 'the seed catalogue is immutable');
END;

