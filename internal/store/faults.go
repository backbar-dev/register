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
	CreatedAt                      time.Time
}

const faultSelect = `SELECT id, asset_id, reporter, details, photo IS NOT NULL, created_at FROM faults WHERE `

func readFault(row scanner) (Fault, error) {
	var f Fault
	var created string
	err := row.Scan(&f.ID, &f.AssetID, &f.Reporter, &f.Details, &f.HasPhoto, &created)
	f.CreatedAt = parseTime(created)
	return f, absent(err)
}

func (s *Store) Faults(ctx context.Context, scope ownership.Scope, offset int, latestFor string) ([]Fault, error) {
	cond, args, err := scope.Where("faults")
	if err != nil {
		return nil, err
	}
	limit := PageSize + 1
	if latestFor != "" {
		// Filter before paging so a busy day on another item cannot hide a report.
		// faults_recent orders the search. The register caps reports at 1,000.
		cond = "(" + cond + ") AND asset_id = ?"
		args = append(args, latestFor)
		limit, offset = 1, 0
	}
	return queryList(ctx, s.db, faultSelect+cond+` ORDER BY created_at DESC LIMIT ? OFFSET ?`,
		func(rows *sql.Rows) (Fault, error) { return readFault(rows) }, append(args, limit, offset)...)
}

func (s *Store) Fault(ctx context.Context, grant ownership.Grant) (Fault, error) {
	cond, args, err := grant.Where("faults", ownership.Read)
	if err != nil {
		return Fault{}, err
	}
	return readFault(s.db.QueryRowContext(ctx, faultSelect+cond, args...))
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
