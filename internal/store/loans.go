package store

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"time"

	"github.com/backbar-dev/circuit/ownership"
)

type Loan struct {
	ID, AssetID, Borrower, RecordedBy, Notes string
	CreatedAt, DueAt, ReturnedAt             time.Time
}

func (l Loan) Status(now time.Time) string {
	switch {
	case !l.ReturnedAt.IsZero():
		return "Returned"
	case !l.DueAt.After(now):
		return "Overdue"
	default:
		return "On loan"
	}
}

const loanSelect = `SELECT id, asset_id, borrower, recorded_by, notes, created_at, due_at, COALESCE(returned_at, '') FROM loans WHERE `

func readLoan(row scanner) (Loan, error) {
	var l Loan
	var created, due, returned string
	if err := row.Scan(&l.ID, &l.AssetID, &l.Borrower, &l.RecordedBy, &l.Notes, &created, &due, &returned); err != nil {
		return l, absent(err)
	}
	l.CreatedAt = parseTime(created)
	l.DueAt = parseTime(due)
	l.ReturnedAt = parseTime(returned)
	return l, nil
}

func timestamp(t time.Time) string {
	return t.UTC().Truncate(time.Second).Format(time.RFC3339)
}

func parseTime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s)
	return t
}

func (s *Store) Loans(ctx context.Context, scope ownership.Scope, offset int, overdue bool, now time.Time) ([]Loan, error) {
	cond, args, err := scope.Where("loans")
	if err != nil {
		return nil, err
	}
	q := loanSelect + cond + ` ORDER BY created_at DESC LIMIT ? OFFSET ?`
	if overdue {
		q = loanSelect + cond + ` AND returned_at IS NULL AND due_at <= ? ORDER BY due_at LIMIT ? OFFSET ?`
		args = append(args, timestamp(now))
	}
	return queryList(ctx, s.db, q, func(rows *sql.Rows) (Loan, error) { return readLoan(rows) }, append(args, PageSize+1, offset)...)
}

func (s *Store) Loan(ctx context.Context, grant ownership.Grant) (Loan, error) {
	cond, args, err := grant.Where("loans", ownership.Read)
	if err != nil {
		return Loan{}, err
	}
	return readLoan(s.db.QueryRowContext(ctx, loanSelect+cond, args...))
}

// LoanRevision identifies the history the operator saw. Returning a loan
// keeps its row. Neither corrections nor another item's loans advance this
// counter. The workspace limits the entire history to maxRecords rows.
func (s *Store) LoanRevision(ctx context.Context, scope ownership.Scope, assetID string) (string, error) {
	cond, args, err := scope.Where("loans")
	if err != nil {
		return "", err
	}
	// A competing checkout can commit after the catalogue was read.
	// Only offer a revision if the same snapshot has no open loan.
	var count, returned int
	err = s.db.QueryRowContext(ctx, `/* scan: count this item across at most 1000 retained loans, including returns */
        SELECT count(*), count(returned_at) FROM loans WHERE `+cond+` AND asset_id = ?`, append(args, assetID)...).Scan(&count, &returned)
	if err != nil {
		return "", err
	}
	if count != returned {
		return "", ErrOnLoan
	}
	return strconv.Itoa(count), nil
}

func (s *Store) RecordLoan(ctx context.Context, grant ownership.Grant, a Asset, due time.Time, notes, revision string) (string, error) {
	borrower, err := grant.Owner("loans")
	if err != nil {
		return "", err
	}
	recordedBy, err := grant.RecordedBy("loans")
	if err != nil {
		return "", err
	}
	now := parseTime(s.now())
	notes = strings.TrimSpace(notes)
	if err := validLoan(due, now, notes); err != nil {
		return "", err
	}
	switch {
	case a.Retired:
		return "", Sentence("Retired equipment cannot be loaned.")
	case a.Condition == "Needs attention":
		return "", Sentence("This equipment needs attention before it can be loaned.")
	}
	id := newID()
	err = s.write(ctx, func(tx *sql.Tx) error {
		var onLoan, retired, needsAttention, reserved bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM availability WHERE id = ?),
            EXISTS (SELECT 1 FROM assets WHERE id = ? AND retired = 1),
            EXISTS (SELECT 1 FROM equipment_condition WHERE id = ? AND occurred_at >= ? AND condition = 'Needs attention'),
            EXISTS (SELECT 1 FROM reservations WHERE asset_id = ? AND ends_at > ?)`,
			a.ID, a.ID, a.ID, a.BaselineConditionAt, a.ID, timestamp(now)).Scan(&onLoan, &retired, &needsAttention, &reserved); err != nil {
			return err
		}
		switch {
		case retired:
			return Sentence("Retired equipment cannot be loaned.")
		case needsAttention:
			return Sentence("This equipment needs attention before it can be loaned.")
		case onLoan:
			return ErrOnLoan
		case reserved:
			return ErrReserved
		}
		// Availability returns to true after a return. The original form
		// must still be stale when a delayed save reaches either process.
		var total, previous int
		if err := tx.QueryRowContext(ctx, `/* scan: check the 1000 loan limit and item history together */
			SELECT count(*), count(*) FILTER (WHERE asset_id = ?) FROM loans`, a.ID).Scan(&total, &previous); err != nil {
			return err
		}
		if revision != strconv.Itoa(previous) {
			return ErrLoanChanged
		}
		if total >= s.rowLimit(maxRecords) {
			return Sentence("This workspace has reached its loan limit.")
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO loans (id, asset_id, borrower, recorded_by, notes, created_at, due_at)
            VALUES (?, ?, ?, ?, ?, ?, ?)`, id, a.ID, borrower, recordedBy, notes, timestamp(now), timestamp(due))
		return err
	})
	if err != nil {
		return "", err
	}
	return id, nil
}

const ErrLoanChanged Sentence = "This equipment record has changed. Review it and try again."
const ErrOnLoan Sentence = "This equipment is already on loan."
const ErrLoanDue Sentence = "Choose a due time after the loan starts and within three months."

func validLoan(due, from time.Time, notes string) error {
	switch {
	case !due.After(from) || due.After(from.AddDate(0, 3, 0)):
		return ErrLoanDue
	case !validText(notes, 0, 600):
		return Sentence("Enter loan notes of up to 600 characters.")
	}
	return nil
}

func (s *Store) EditLoan(ctx context.Context, grant ownership.Grant, due time.Time, notes string, returned bool) error {
	cond, args, err := grant.Where("loans", ownership.Edit)
	if err != nil {
		return err
	}
	notes = strings.TrimSpace(notes)
	return s.write(ctx, func(tx *sql.Tx) error {
		loan, err := readLoan(tx.QueryRowContext(ctx, loanSelect+cond, args...))
		if err != nil {
			return err
		}
		if !loan.ReturnedAt.IsZero() {
			if returned {
				return nil
			}
			return Sentence("This loan was already returned.")
		}
		if returned {
			return ownership.Changed(tx.ExecContext(ctx, `UPDATE loans SET returned_at = ? WHERE `+cond,
				append([]any{timestamp(parseTime(s.now()))}, args...)...))
		}
		if err := validLoan(due, loan.CreatedAt, notes); err != nil {
			return err
		}
		return ownership.Changed(tx.ExecContext(ctx, `UPDATE loans SET due_at = ?, notes = ? WHERE `+cond,
			append([]any{timestamp(due), notes}, args...)...))
	})
}
