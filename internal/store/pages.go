package store

import "database/sql"

// LastEventOfKind returns the time of the newest event of one kind, or "".
func (s *Store) LastEventOfKind(kind string) (string, error) {
	var ts sql.NullString
	if err := s.db.QueryRow(`SELECT MAX(ts) FROM events WHERE kind = ?`, kind).Scan(&ts); err != nil {
		return "", err
	}
	return ts.String, nil
}

// NewestInventory returns the payload of the newest stored inventory, following a
// same_as link, or "" if there is none.
func (s *Store) NewestInventory() (string, error) {
	var id int64
	err := s.db.QueryRow(`SELECT id FROM events_raw WHERE agent='inventory' ORDER BY id DESC LIMIT 1`).Scan(&id)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return s.resolveInventory(id)
}
