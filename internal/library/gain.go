package library

import "database/sql"

// MaxGain bounds a volume adjustment, in dB either way.
const MaxGain = 12.0

// Gains returns every song's volume adjustment in dB, by path. Songs at
// normal volume are left out.
func (l *Library) Gains() (map[string]float64, error) {
	rows, err := l.db.Query("SELECT path, gain FROM track_gain")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]float64{}
	for rows.Next() {
		var p string
		var g float64
		if err := rows.Scan(&p, &g); err != nil {
			return nil, err
		}
		out[p] = g
	}
	return out, rows.Err()
}

// Gain returns path's volume adjustment in dB (0: normal).
func (l *Library) Gain(path string) (float64, error) {
	var g float64
	err := l.db.QueryRow("SELECT gain FROM track_gain WHERE path = ?", path).Scan(&g)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return g, err
}

// SetGain sets the volume adjustment of every path to db (0: back to
// normal), clamped to ±MaxGain.
func (l *Library) SetGain(paths []string, db float64) error {
	db = max(-MaxGain, min(MaxGain, db))
	tx, err := l.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := "DELETE FROM track_gain WHERE path = ?"
	args := func(p string) []any { return []any{p} }
	if db != 0 {
		q = "INSERT INTO track_gain(path, gain) VALUES (?, ?) ON CONFLICT(path) DO UPDATE SET gain = excluded.gain"
		args = func(p string) []any { return []any{p, db} }
	}
	stmt, err := tx.Prepare(q)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, p := range paths {
		if _, err := stmt.Exec(args(p)...); err != nil {
			return err
		}
	}
	return tx.Commit()
}
