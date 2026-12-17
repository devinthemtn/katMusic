package library

import (
	"context"
	"strings"
)

// FavoritePaths lists every starred path.
func (l *Library) FavoritePaths() ([]string, error) {
	rows, err := l.db.Query("SELECT path FROM favorites")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// SetFavorites stars (on) or unstars paths, all in one transaction.
func (l *Library) SetFavorites(paths []string, on bool) error {
	q := "DELETE FROM favorites WHERE path = ?"
	if on {
		q = "INSERT OR IGNORE INTO favorites(path) VALUES (?)"
	}
	tx, err := l.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare(q)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, p := range paths {
		if _, err := stmt.Exec(p); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// FavoriteTracks returns the starred tracks still in the library, most
// recently starred first.
func (l *Library) FavoriteTracks(ctx context.Context) ([]Track, error) {
	cols := "t." + strings.ReplaceAll(trackCols, ", ", ", t.")
	return l.queryTracks(ctx, "SELECT "+cols+" FROM tracks t JOIN favorites f ON f.path = t.path ORDER BY f.added_at DESC, f.rowid DESC")
}
