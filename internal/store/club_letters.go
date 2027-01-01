package store

import (
	"context"
	"strings"
	"time"

	"github.com/backbar-dev/circuit/ownership"
)

type ClubLetterEvent struct {
	Account, Kind, Record        string
	EquipmentName, EquipmentCode string
	At                           time.Time
}

// ClubLetters reads just event references and immutable equipment labels.
// Read the prepared dataset and generation in one snapshot. An empty result
// still carries the reset flag. Each account gets a place before the list
// fills by recency. A return wins ties with its original loan.
func (s *Store) ClubLetters(ctx context.Context, loans, faults, repairs, equipment ownership.Scope) ([]ClubLetterEvent, error) {
	if s.DemoGeneration() == "" {
		return nil, ErrDemoVisitEnded
	}
	lw, args, err := loans.WhereContext(ctx, "loans")
	if err != nil {
		return nil, err
	}
	fw, fa, err := faults.WhereContext(ctx, "faults")
	if err != nil {
		return nil, err
	}
	rw, ra, err := repairs.WhereContext(ctx, "fault_repairs")
	if err != nil {
		return nil, err
	}
	aw, aa, err := equipment.WhereContext(ctx, "baseline_assets")
	if err != nil {
		return nil, err
	}

	query := `WITH demo_loans AS (
		SELECT id, asset_id, borrower, created_at, returned_at FROM loans
		WHERE (` + lw + `) AND recorded_by = 'admin@example.com'
			AND borrower IN ('member@example.com','admin@example.com')
 ), reports AS (
  SELECT id, asset_id, reporter, created_at FROM faults
  WHERE (` + fw + `) AND reporter IN ('member@example.com','admin@example.com')
 ), events(kind, record, asset_id, person, occurred) AS (
		SELECT 'loan', id, asset_id, borrower, created_at FROM demo_loans
		UNION ALL
		SELECT 'returned', id, asset_id, borrower, returned_at FROM demo_loans WHERE returned_at IS NOT NULL
		UNION ALL
  SELECT 'damage', id, asset_id, reporter, created_at FROM reports
  UNION ALL
  SELECT 'repaired', reports.id, asset_id, reporter, recorded_at FROM reports
  JOIN (SELECT fault_id, recorded_at FROM fault_repairs WHERE ` + rw + `) ON fault_id = reports.id
	), recipients(account) AS (
		VALUES ('member'), ('admin')
	), ranked AS (
		SELECT account, kind, record, asset_id, occurred,
			row_number() OVER (PARTITION BY account ORDER BY occurred DESC, record DESC, kind DESC) AS pos
		FROM events JOIN recipients ON account = 'admin' OR person = 'member@example.com'
	), chosen AS (
		SELECT * FROM ranked ORDER BY (pos = 1) DESC, occurred DESC, record DESC, kind DESC, account LIMIT 20
	), generation AS (
		SELECT coalesce((` + readDemoGeneration + `) = ?, 0) AS valid
	)
	SELECT valid, coalesce(account,''), coalesce(kind,''), coalesce(record,''), coalesce(occurred,''),
		coalesce(baseline_assets.name,''), coalesce(baseline_assets.code,'')
	FROM generation LEFT JOIN chosen ON valid
	LEFT JOIN baseline_assets ON baseline_assets.id = chosen.asset_id AND (` + aw + `)
	ORDER BY occurred DESC, record DESC, kind DESC, account`
	args = append(args, fa...)
	args = append(args, ra...)
	args = append(args, s.demoGeneration)
	rows, err := s.db.QueryContext(ctx, query, append(args, aa...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var events []ClubLetterEvent
	for rows.Next() {
		var valid bool
		var e ClubLetterEvent
		var at string
		if err := rows.Scan(&valid, &e.Account, &e.Kind, &e.Record, &at, &e.EquipmentName, &e.EquipmentCode); err != nil {
			return nil, err
		}
		if !valid {
			return nil, ErrDemoVisitEnded
		}
		if len(e.Record) != 26 || e.Record[0] > '7' || strings.Trim(e.Record, crockford) != "" {
			continue
		}
		e.At, err = time.Parse(time.RFC3339, at)
		if err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, rows.Err()
}
