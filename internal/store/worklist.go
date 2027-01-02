package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/backbar-dev/circuit/ownership"
)

const adminWorkListSize = 5

// OpenFaults returns the oldest visible damage reports without a visible
// repair. The full list remains available on the damage reports page.
func (s *Store) OpenFaults(ctx context.Context, faults, repairs ownership.Scope) ([]Fault, error) {
	selectSQL, selectArgs, err := faultSelect(repairs)
	if err != nil {
		return nil, err
	}
	faultCond, faultArgs, err := faults.Where("faults")
	if err != nil {
		return nil, err
	}
	query := selectSQL + "(" + faultCond + `) AND repair_id IS NULL
		ORDER BY created_at, faults.id LIMIT ?`
	args := append(append(selectArgs, faultArgs...), adminWorkListSize)
	return queryList(ctx, s.db, query, func(rows *sql.Rows) (Fault, error) { return readFault(rows) }, args...)
}

// LoanWorklist returns upcoming and overdue open loans in due-date order. The
// upcoming window is supplied by the caller in the app's local time zone.
func (s *Store) LoanWorklist(ctx context.Context, scope ownership.Scope, now, dueThrough time.Time) (due, overdue []Loan, err error) {
	cond, args, err := scope.Where("loans")
	if err != nil {
		return nil, nil, err
	}
	list := func(predicate string, values ...any) ([]Loan, error) {
		queryArgs := append(append([]any(nil), args...), values...)
		queryArgs = append(queryArgs, adminWorkListSize)
		query := loanSelect + "(" + cond + ")" + predicate + ` ORDER BY due_at, id LIMIT ?`
		return queryList(ctx, s.db, query, func(rows *sql.Rows) (Loan, error) { return readLoan(rows) }, queryArgs...)
	}
	due, err = list(` AND returned_at IS NULL AND due_at > ? AND due_at <= ?`, timestamp(now), timestamp(dueThrough))
	if err != nil {
		return nil, nil, err
	}
	overdue, err = list(` AND returned_at IS NULL AND due_at <= ?`, timestamp(now))
	if err != nil {
		return nil, nil, err
	}
	return due, overdue, nil
}
