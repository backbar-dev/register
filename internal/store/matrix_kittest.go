//go:build kittest

package store

import "database/sql"

// MatrixDB lets the fixture seed the same database the handlers use.
func (s *Store) MatrixDB() *sql.DB { return s.db }

// WithReservationIDForTest lets the matrix find a reservation by its ID.
// A reservation contains no editable text in which to put a test marker.
func (s *Store) WithReservationIDForTest(next func() string) { s.reservationID = next }

func NewIDForTest() string { return newID() }
