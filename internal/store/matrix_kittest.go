//go:build kittest

package store

import "database/sql"

// MatrixDB lets the fixture seed the same database the handlers use.
func (s *Store) MatrixDB() *sql.DB { return s.db }

// WithReservationIDForTest lets the matrix find a reservation by its ID.
// A reservation contains no editable text in which to put a test marker.
func (s *Store) WithReservationIDForTest(next func() string) { s.reservationID = next }

// WithRepairIDForTest marks the new maintenance record and its link to the
// report. The link itself has no editable text.
func (s *Store) WithRepairIDForTest(next func() string) { s.repairID = next }

func NewIDForTest() string { return newID() }
