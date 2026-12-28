//go:build kittest

package store

import "database/sql"

// MatrixDB lets the fixture seed the same database the handlers use.
func (s *Store) MatrixDB() *sql.DB { return s.db }

func NewIDForTest() string { return newID() }
