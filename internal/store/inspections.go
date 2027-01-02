package store

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/backbar-dev/circuit/ownership"
)

type Inspection struct {
	ID, AssetID, Kind, Condition, Details string
	OccurredAt                            time.Time
	Baseline                              bool
}

const inspectionSelect = `SELECT id, asset_id, kind, condition, details, occurred_at FROM inspections WHERE `
const baselineInspectionSelect = `SELECT id, asset_id, kind, condition, details, occurred_at FROM baseline_inspections WHERE `

func readInspection(row scanner, baseline bool) (Inspection, error) {
	i := Inspection{Baseline: baseline}
	var at string
	err := row.Scan(&i.ID, &i.AssetID, &i.Kind, &i.Condition, &i.Details, &at)
	i.OccurredAt = parseTime(at)
	return i, absent(err)
}

func (s *Store) Inspections(ctx context.Context, scope, seedScope ownership.Scope, assetID string, offset int) ([]Inspection, error) {
	local, localArgs, err := scope.Where("inspections")
	if err != nil {
		return nil, err
	}
	base, baseArgs, err := seedScope.Where("baseline_inspections")
	if err != nil {
		return nil, err
	}
	q := ` AND asset_id = ? ORDER BY occurred_at DESC, id DESC LIMIT ?`
	// Each source supplies at most the prefix a merged page can contain.
	take := offset + PageSize + 1
	baseline, err := queryList(ctx, s.db, baselineInspectionSelect+base+q, func(rows *sql.Rows) (Inspection, error) {
		return readInspection(rows, true)
	}, append(baseArgs, assetID, take)...)
	if err != nil {
		return nil, err
	}
	list, err := queryList(ctx, s.db, inspectionSelect+local+q, func(rows *sql.Rows) (Inspection, error) {
		return readInspection(rows, false)
	}, append(localArgs, assetID, take)...)
	if err != nil {
		return nil, err
	}
	list = append(list, baseline...)
	slices.SortFunc(list, func(a, b Inspection) int {
		if n := b.OccurredAt.Compare(a.OccurredAt); n != 0 {
			return n
		}
		return strings.Compare(b.ID, a.ID)
	})
	return list[min(offset, len(list)):min(take, len(list))], nil
}

func (s *Store) Inspection(ctx context.Context, grant ownership.Grant) (Inspection, error) {
	cond, args, err := grant.Where("inspections", ownership.Read)
	if err != nil {
		return Inspection{}, err
	}
	return readInspection(s.db.QueryRowContext(ctx, inspectionSelect+cond, args...), false)
}

const ErrInspectionMatch Sentence = "The same work is already recorded for this equipment at that time. No additional record was saved."

func (s *Store) RecordInspection(ctx context.Context, grant ownership.Grant, a Asset, i Inspection, reviewed string) (string, error) {
	return s.recordWork(ctx, grant, nil, a, i, reviewed)
}

// RecordRepair writes the maintenance entry and closes the named report
// together. A conflicting save must not leave unrelated work in the history.
func (s *Store) RecordRepair(ctx context.Context, grant, repair ownership.Grant, a Asset, i Inspection, reviewed string) (string, error) {
	if i.Kind != "Maintenance" {
		return "", Sentence("A repair must be recorded as maintenance.")
	}
	return s.recordWork(ctx, grant, &repair, a, i, reviewed)
}

const ErrRepaired Sentence = "This report already has a repair. No additional work was saved."

func (s *Store) recordWork(ctx context.Context, grant ownership.Grant, repair *ownership.Grant, a Asset, i Inspection, reviewed string) (string, error) {
	if _, err := grant.Owner("inspections"); err != nil {
		return "", err
	}
	i.Details = strings.TrimSpace(i.Details)
	if err := s.validInspection(i); err != nil {
		return "", err
	}
	nextID := newID
	if repair != nil {
		nextID = s.repairID
	}
	newInspectionID := nextID()
	id := newInspectionID
	err := s.write(ctx, func(tx *sql.Tx) error {
		var under string
		var args []any
		var err error
		if repair != nil {
			under, args, err = repair.UnderContext(ctx, "fault_repairs")
			if err != nil {
				return err
			}
			// Check again after acquiring the write lock. A retry must see the
			// repair first, even when the submitted findings also match.
			var closed bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM fault_repairs
     WHERE fault_id = faults.id) FROM faults WHERE asset_id = ? AND (`+under+`)`,
				append([]any{a.ID}, args...)...).Scan(&closed); err != nil {
				return absent(err)
			}
			if closed {
				return ErrRepaired
			}
		}
		id, err = s.saveInspection(ctx, tx, newInspectionID, a.ID, i, reviewed)
		if err != nil || repair == nil {
			return err
		}
		return ownership.Changed(tx.ExecContext(ctx, `INSERT INTO fault_repairs(id, fault_id, recorded_at)
    SELECT ?, faults.id, ? FROM faults WHERE asset_id = ? AND (`+under+`)`,
			append([]any{id, timestamp(parseTime(s.now())), a.ID}, args...)...))
	})
	return id, err
}

// The original form asks for a check. A deliberate repeat names the last
// matching row the organiser reviewed. A retry of either submission sees
// the newly inserted row instead. Older forms omit the check altogether.
func (s *Store) saveInspection(ctx context.Context, tx *sql.Tx, id, assetID string, i Inspection, reviewed string) (string, error) {
	if reviewed != "" {
		var match string
		err := tx.QueryRowContext(ctx, `SELECT id FROM inspections
 WHERE asset_id = ? AND occurred_at = ? AND kind = ? AND condition = ? AND details = ?
 ORDER BY rowid DESC LIMIT 1`, assetID, timestamp(i.OccurredAt), i.Kind, i.Condition, i.Details).Scan(&match)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}
		if err == nil && reviewed != match {
			return match, ErrInspectionMatch
		}
	}
	var total int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM inspections`).Scan(&total); err != nil {
		return "", err
	}
	if total >= s.rowLimit(maxRecords) {
		return "", Sentence("This workspace has reached its maintenance record limit.")
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO inspections VALUES (?, ?, ?, ?, ?, ?)`, id, assetID, i.Kind, i.Condition, i.Details, timestamp(i.OccurredAt))
	return id, err
}

func (s *Store) EditInspection(ctx context.Context, grant ownership.Grant, i Inspection) error {
	cond, args, err := grant.Where("inspections", ownership.Edit)
	if err != nil {
		return err
	}
	i.Details = strings.TrimSpace(i.Details)
	if err := s.validInspection(i); err != nil {
		return err
	}
	return s.write(ctx, func(tx *sql.Tx) error {
		err := ownership.Changed(tx.ExecContext(ctx, `UPDATE inspections SET kind = ?, condition = ?, details = ?, occurred_at = ? WHERE `+cond,
			append([]any{i.Kind, i.Condition, i.Details, timestamp(i.OccurredAt)}, args...)...))
		if err != nil && strings.Contains(err.Error(), "a repair must remain maintenance") {
			return Sentence("This work closes a damage report. Keep the record type as maintenance.")
		}
		return err
	})
}

func (s *Store) validInspection(i Inspection) error {
	switch {
	case i.Kind != "Inspection" && i.Kind != "Maintenance":
		return Sentence("Choose inspection or maintenance.")
	case !validCondition(i.Condition):
		return Sentence("Choose a condition from the list.")
	case i.OccurredAt.Before(time.Date(1953, 1, 1, 0, 0, 0, 0, time.UTC)) || i.OccurredAt.After(parseTime(s.now())):
		return Sentence("Enter a date and time between the club’s opening in 1953 and now.")
	case !validText(i.Details, 1, 1500):
		return Sentence("Describe the work in up to 1,500 characters.")
	}
	return nil
}

// CorrectionPage locates a proposed edit in the same merged order as Inspections.
// Exclude the old row so moving it backwards does not count it twice.
func (s *Store) CorrectionPage(ctx context.Context, scope, seedScope ownership.Scope, assetID, id string, at time.Time) (int, error) {
	local, args, err := scope.Where("inspections")
	if err != nil {
		return 0, err
	}
	base, seedArgs, err := seedScope.Where("baseline_inspections")
	if err != nil {
		return 0, err
	}
	const ahead = " AND asset_id = ? AND (occurred_at, id) > (?, ?)"
	var club, workspace int
	stamp := timestamp(at)
	err = s.db.QueryRowContext(ctx, "SELECT count(*) FROM baseline_inspections WHERE "+base+ahead, append(seedArgs, assetID, stamp, id)...).Scan(&club)
	if err != nil {
		return 0, err
	}
	err = s.db.QueryRowContext(ctx, "SELECT count(*) FROM inspections WHERE "+local+ahead+" AND id <> ?", append(args, assetID, stamp, id, id)...).Scan(&workspace)
	if err != nil {
		return 0, err
	}
	return (club+workspace)/PageSize + 1, nil
}
