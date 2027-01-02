package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/backbar-dev/circuit/ownership"
)

type Fault struct {
	ID, AssetID, Reporter, Details string
	HasPhoto                       bool
	RepairID                       string
	RepairedAt                     time.Time
	CreatedAt                      time.Time
}

// Do not join inspection text. It is private even to the person who reported
// the damage. Only the administrator uses the repair key to find that work.
func faultSelect(repairs ownership.Scope) (string, []any, error) {
	visible, args, err := repairs.Where("fault_repairs")
	if err != nil {
		return "", nil, err
	}
	return `SELECT id, asset_id, reporter, details, photo IS NOT NULL, created_at,
 coalesce(repair_id, ''), coalesce(recorded_at, '') FROM faults
 LEFT JOIN (SELECT id AS repair_id, fault_id, recorded_at FROM fault_repairs WHERE ` + visible + `)
 ON fault_id = faults.id WHERE `, args, nil
}

func readFault(row scanner) (Fault, error) {
	var f Fault
	var created, repaired string
	err := row.Scan(&f.ID, &f.AssetID, &f.Reporter, &f.Details, &f.HasPhoto, &created, &f.RepairID, &repaired)
	f.RepairedAt = parseTime(repaired)
	f.CreatedAt = parseTime(created)
	return f, absent(err)
}

func (s *Store) Faults(ctx context.Context, scope, repairs ownership.Scope, offset int, latestFor string) ([]Fault, error) {
	cond, args, err := scope.Where("faults")
	if err != nil {
		return nil, err
	}
	order := `created_at DESC, faults.id DESC`
	limit := PageSize + 1
	if latestFor != "" {
		// Filter before paging so a busy day on another item cannot hide a report.
		// A more recent repair must not hide a fault at checkout.
		order = `repair_id IS NOT NULL, ` + order
		cond = "(" + cond + ") AND asset_id = ?"
		args = append(args, latestFor)
		limit, offset = 1, 0
	}
	query, prefix, err := faultSelect(repairs)
	if err != nil {
		return nil, err
	}
	return queryList(ctx, s.db, query+cond+` ORDER BY `+order+` LIMIT ? OFFSET ?`,
		func(rows *sql.Rows) (Fault, error) { return readFault(rows) }, append(append(prefix, args...), limit, offset)...)
}

func (s *Store) Fault(ctx context.Context, grant ownership.Grant, repairs ownership.Scope) (Fault, error) {
	cond, args, err := grant.Where("faults", ownership.Read)
	if err != nil {
		return Fault{}, err
	}
	query, prefix, err := faultSelect(repairs)
	if err != nil {
		return Fault{}, err
	}
	return readFault(s.db.QueryRowContext(ctx, query+cond, append(prefix, args...)...))
}

// DamageForAsset returns one visible open report and the latest recorded
// repair independently. Fixing a second fault must not hide an earlier one.
func (s *Store) DamageForAsset(ctx context.Context, scope, repairs ownership.Scope, assetID string) ([]Fault, error) {
	cond, args, err := scope.Where("faults")
	if err != nil {
		return nil, err
	}
	visible, prefix, err := repairs.Where("fault_repairs")
	if err != nil {
		return nil, err
	}
	// The equipment is a filter only. The repair scope already checks the
	// parent report. Expose only its link and the recording date.
	query := `WITH links AS (
 SELECT fault_id, recorded_at FROM fault_repairs WHERE (` + visible + `)
 AND fault_id IN (SELECT id FROM faults WHERE asset_id = ?)
 ), outstanding AS (
 SELECT id, created_at FROM faults WHERE (` + cond + `) AND asset_id = ?
 AND NOT EXISTS (SELECT 1 FROM links WHERE fault_id = faults.id)
 ORDER BY created_at DESC, id DESC LIMIT 1
 ), recent AS (
 SELECT fault_id, recorded_at FROM links ORDER BY recorded_at DESC, fault_id DESC LIMIT 1
 ) SELECT id, created_at, '' FROM outstanding UNION ALL SELECT fault_id, '', recorded_at FROM recent`
	return queryList(ctx, s.db, query, func(rows *sql.Rows) (Fault, error) {
		var f Fault
		var created, recorded string
		err := rows.Scan(&f.ID, &created, &recorded)
		f.CreatedAt, f.RepairedAt = parseTime(created), parseTime(recorded)
		return f, err
	}, append(append(append(prefix, assetID), args...), assetID)...)
}

func (s *Store) FaultPhoto(ctx context.Context, grant ownership.Grant) ([]byte, error) {
	cond, args, err := grant.Where("faults", ownership.Read)
	if err != nil {
		return nil, err
	}
	var photo []byte
	err = s.db.QueryRowContext(ctx, `SELECT photo FROM faults WHERE `+cond+` AND photo IS NOT NULL`, args...).Scan(&photo)
	return photo, absent(err)
}

const ErrFaultMatch Sentence = "You’ve already sent a matching report for this item."

func (s *Store) ReportFault(ctx context.Context, grant ownership.Grant, scope ownership.Scope, a Asset, details string, photo []byte, repeatOf string) (string, error) {
	owner, err := grant.Owner("faults")
	if err != nil {
		return "", err
	}
	details = strings.TrimSpace(details)
	if !validText(details, 1, 1500) {
		return "", Sentence("Describe the damage in up to 1,500 characters.")
	}
	cond, args, err := scope.Where("faults")
	if err != nil {
		return "", err
	}
	// Even a member who can see all reports can only match their own.
	// Compare the stored photo, including its absence, under the write lock.
	args = append(args, owner, a.ID, details, photo)
	id := newID()
	var match string
	err = s.write(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `SELECT id FROM faults WHERE (`+cond+`)
 AND reporter = ? AND asset_id = ? AND details = ? AND photo IS ?
 ORDER BY rowid DESC LIMIT 1`, args...).Scan(&match)
		switch {
		case err != nil && !errors.Is(err, sql.ErrNoRows):
			return err
		case err == nil && match != repeatOf:
			// A repeat names the report the writer just saw. A second
			// click will find the newer report instead.
			return ErrFaultMatch
		}
		var total int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM faults`).Scan(&total); err != nil {
			return err
		}
		if total >= s.rowLimit(maxRecords) {
			return Sentence("This workspace has reached its damage report limit.")
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO faults VALUES (?, ?, ?, ?, ?, ?)`, id, a.ID, owner, details, photo, timestamp(parseTime(s.now())))
		return err
	})
	if errors.Is(err, ErrFaultMatch) {
		return match, err
	}
	return id, err
}
