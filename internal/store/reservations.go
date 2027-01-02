package store

import (
	"context"
	"database/sql"
	"slices"
	"time"

	"github.com/backbar-dev/circuit/ownership"
)

// A Slot is a suggestion until Register commits it. The booking page and
// Register use the same rolling fortnight of local weekend sessions. This
// does not depend on either demo resetting first.
type Slot struct{ Boat, Day, Session string }

type Reservation struct {
	ID string
	Slot
}

func (a Asset) SailingDinghy() bool {
	return a.Baseline && a.CategoryID == "dinghy" && a.ID != ""
}

// Times returns the local sailing hours. Accept only the exact calendar
// date and session names the picker can emit.
func (slot Slot) Times(zone *time.Location) (start, end time.Time, ok bool) {
	day, err := time.ParseInLocation(time.DateOnly, slot.Day, zone)
	if err != nil || (day.Weekday() != time.Saturday && day.Weekday() != time.Sunday) {
		return start, end, false
	}
	var hour int
	switch slot.Session {
	case "Morning":
		hour = 8
	case "Afternoon":
		hour = 13
	default:
		return start, end, false
	}
	start = time.Date(day.Year(), day.Month(), day.Day(), hour, 0, 0, 0, zone)
	return start, start.Add(4*time.Hour + 30*time.Minute), true
}

// SailingNow gives the picker and the final write the same clock.
func (s *Store) SailingNow(zone *time.Location) time.Time { return parseTime(s.now()).In(zone) }

const sailingDays = 14

func (slot Slot) Offered(now time.Time) bool {
	start, _, ok := slot.Times(now.Location())
	limit := time.Date(now.Year(), now.Month(), now.Day()+sailingDays, 0, 0, 0, 0, now.Location())
	return ok && start.After(now) && start.Before(limit)
}

// NextFreeSession is for display on the catalogue, from the same public
// snapshot as the picker. Only Reserve can commit a choice.
func (a Asset) NextFreeSession(now time.Time) (Slot, bool) {
	for offset := range sailingDays {
		day := now.AddDate(0, 0, offset).Format(time.DateOnly)
		for _, session := range []string{"Morning", "Afternoon"} {
			slot := Slot{Boat: a.ID, Day: day, Session: session}
			if slot.Offered(now) && !slices.Contains(a.Reserved, slot) {
				return slot, true
			}
		}
	}
	return Slot{}, false
}

func (slot Slot) String() string {
	day, _ := time.Parse(time.DateOnly, slot.Day)
	return day.Format("Mon 2 Jan") + " · " + slot.Session
}

const (
	ErrSlotUnavailable Sentence = "That session is taken."
	ErrSailingClosed   Sentence = "Choose a future weekend session within the next 14 days."
	ErrBoatUnavailable Sentence = "This dinghy is no longer available."
	ErrReserved        Sentence = "This dinghy has a reservation. Wait until it ends or cancel it from the booking account."
)

// Reserve checks the latest equipment state under the same SQLite writer
// lock as RecordLoan and RetireAsset. No permission comes from Bookings.
func (s *Store) Reserve(ctx context.Context, grant ownership.Grant, slot Slot, zone *time.Location) error {
	owner, err := grant.Owner("reservations")
	if err != nil {
		return err
	}
	if s.DemoGeneration() == "" {
		return ownership.ErrNotFound
	}
	id := s.reservationID()
	return s.write(ctx, func(tx *sql.Tx) error {
		now := s.SailingNow(zone)
		if !slot.Offered(now) {
			return ErrSailingClosed
		}
		_, end, _ := slot.Times(zone)
		// One active row per slot. A retry by the same account keeps the
		// original ID. Another account learns only that the slot is taken.
		var taken, own bool
		if err := tx.QueryRowContext(ctx, `SELECT 1, owner = ? FROM reservations
    WHERE asset_id=? AND day=? AND session=?`, owner, slot.Boat, slot.Day, slot.Session).Scan(&taken, &own); err != nil && err != sql.ErrNoRows {
			return err
		}
		if own {
			return nil
		}
		if taken {
			return ErrSlotUnavailable
		}

		// An inspection can change after a successful booking. Only a new
		// reservation needs to pass the equipment check again.
		var available bool
		// A local inspection supersedes the seeded condition only when
		// recorded at or after the latest baseline inspection, as in Catalogue.
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (
    SELECT 1 FROM baseline_assets b
    WHERE b.id=? AND b.code=b.id AND b.category_id='dinghy' AND b.retired=0
      AND NOT EXISTS (SELECT 1 FROM assets WHERE id=b.id AND retired=1)
      AND NOT EXISTS (SELECT 1 FROM availability WHERE id=b.id)
      AND COALESCE((SELECT condition FROM equipment_condition WHERE id=b.id
          AND occurred_at >= COALESCE((SELECT occurred_at FROM baseline_inspections
            WHERE asset_id=b.id ORDER BY occurred_at DESC LIMIT 1), '')), b.condition) <> 'Needs attention'
  )`, slot.Boat).Scan(&available); err != nil {
			return err
		}
		if !available {
			return ErrBoatUnavailable
		}

		_, err := tx.ExecContext(ctx, `INSERT INTO reservations (id,owner,asset_id,day,session,ends_at) VALUES (?,?,?,?,?,?)`, id, owner, slot.Boat, slot.Day, slot.Session, timestamp(end))
		return err
	})
}

func (s *Store) CancelReservation(ctx context.Context, grant ownership.Grant) error {
	cond, args, err := grant.Where("reservations", ownership.Edit)
	if err != nil {
		return err
	}
	if s.DemoGeneration() == "" {
		return ownership.ErrNotFound
	}
	return s.write(ctx, func(tx *sql.Tx) error {
		return ownership.Changed(tx.ExecContext(ctx, `DELETE FROM reservations WHERE `+cond, args...))
	})
}

// Ten seeded dinghies, four weekend dates, two sessions. Cancelled rows
// are deleted. Each shared demo reset starts with an empty table.
const maxSessions = 10 * 4 * 2

func (s *Store) Reservations(ctx context.Context, scope ownership.Scope) ([]Reservation, error) {
	cond, args, err := scope.Where("reservations")
	if err != nil {
		return nil, err
	}
	return queryList(ctx, s.db, `SELECT id,asset_id,day,session FROM reservations WHERE `+cond+
		` AND ends_at > ? ORDER BY day,session DESC,asset_id LIMIT ?`, func(rows *sql.Rows) (Reservation, error) {
		var r Reservation
		err := rows.Scan(&r.ID, &r.Boat, &r.Day, &r.Session)
		return r, err
	}, append(args, timestamp(s.SailingNow(time.UTC)), maxSessions)...)
}

// ReservedSessions returns the public calendar. The inbox needs the last
// booking first. The catalogue needs the next sailing first. Neither needs
// the account or cancellation key. A direct read of the SQLite view
// keeps its insertion order unless the catalogue overrides it.
func (s *Store) ReservedSessions(ctx context.Context, scope ownership.Scope, now time.Time, newestBookingFirst bool) ([]Slot, error) {
	cond, args, err := scope.WhereContext(ctx, "reserved_sessions")
	if err != nil {
		return nil, err
	}
	order := " ORDER BY day,session DESC"
	if newestBookingFirst {
		order = ""
	}
	return queryList(ctx, s.db, `/* scan: at most 80 sessions per demo reset */
 SELECT asset_id,day,session FROM reserved_sessions WHERE `+cond+` AND day >= ?`+order+` LIMIT ?`, func(rows *sql.Rows) (Slot, error) {
		var v Slot
		err := rows.Scan(&v.Boat, &v.Day, &v.Session)
		return v, err
	}, append(args, now.Format(time.DateOnly), maxSessions)...)
}

func (s *Store) MarkReserved(ctx context.Context, scope ownership.Scope, assets []Asset, zone *time.Location) error {
	now := s.SailingNow(zone)
	slots, err := s.ReservedSessions(ctx, scope, now, false)
	if err != nil {
		return err
	}
	byBoat := make(map[string][]Slot)
	for _, slot := range slots {
		if _, end, ok := slot.Times(zone); ok && end.After(now) {
			byBoat[slot.Boat] = append(byBoat[slot.Boat], slot)
		}
	}
	for i, a := range assets {
		assets[i].Reserved = byBoat[a.ID]
	}
	return nil
}
