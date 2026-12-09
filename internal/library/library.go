package library

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"sync"
)

// Track is a row of the library.
type Track struct {
	ID          int64   `json:"id"`
	Path        string  `json:"path"`
	Title       string  `json:"title"`
	Artist      string  `json:"artist"`
	Album       string  `json:"album"`
	AlbumArtist string  `json:"albumArtist"`
	Genre       string  `json:"genre"`
	Year        int     `json:"year"`
	TrackNo     int     `json:"trackNo"`
	DiscNo      int     `json:"discNo"`
	Duration    float64 `json:"duration"`
}

// Artist summarises one artist (grouped by album artist, falling back to artist).
type Artist struct {
	Name   string `json:"name"`
	Albums int    `json:"albums"`
	Tracks int    `json:"tracks"`
}

// Album summarises one album. ArtPath is a track of the album, used to fetch cover art.
type Album struct {
	Title    string  `json:"title"`
	Artist   string  `json:"artist"`
	Year     int     `json:"year"`
	Tracks   int     `json:"tracks"`
	Duration float64 `json:"duration"`
	ArtPath  string  `json:"artPath"`
}

// Library is the music index. Safe for concurrent use.
type Library struct {
	db *sql.DB

	scanMu sync.Mutex // one scan at a time
}

// New wraps an open database (see Open).
func New(db *sql.DB) *Library { return &Library{db: db} }

// Close closes the database.
func (l *Library) Close() error { return l.db.Close() }

// Folders lists the library folders.
func (l *Library) Folders() ([]string, error) {
	rows, err := l.db.Query("SELECT path FROM folders ORDER BY path")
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

// AddFolder registers a folder (a no-op if it's already there). Scanning is separate.
// A folder inside an existing one is rejected as redundant; adding a parent of
// existing folders absorbs them.
func (l *Library) AddFolder(path string) error {
	path = filepath.Clean(path)
	existing, err := l.Folders()
	if err != nil {
		return err
	}
	for _, f := range existing {
		if f == path || isUnder(path, f) {
			return nil
		}
	}
	tx, err := l.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec("INSERT INTO folders(path) VALUES (?)", path)
	if err != nil {
		return err
	}
	newID, _ := res.LastInsertId()
	for _, f := range existing {
		if isUnder(f, path) {
			// move the child folder's tracks to the new parent, then drop it
			if _, err := tx.Exec("UPDATE tracks SET folder_id = ? WHERE folder_id = (SELECT id FROM folders WHERE path = ?)", newID, f); err != nil {
				return err
			}
			if _, err := tx.Exec("DELETE FROM folders WHERE path = ?", f); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// RemoveFolder drops a folder and its tracks.
func (l *Library) RemoveFolder(path string) error {
	_, err := l.db.Exec("DELETE FROM folders WHERE path = ?", filepath.Clean(path))
	return err
}

// SetDuration records a track's length once it has been played.
func (l *Library) SetDuration(path string, d float64) error {
	_, err := l.db.Exec("UPDATE tracks SET duration = ? WHERE path = ? AND abs(duration - ?) > 0.5", d, path, d)
	return err
}

// Count returns the number of tracks.
func (l *Library) Count() (int, error) {
	var n int
	err := l.db.QueryRow("SELECT count(*) FROM tracks").Scan(&n)
	return n, err
}

const trackCols = "id, path, title, artist, album, album_artist, genre, year, track_no, disc_no, duration"

// Natural album order: album artist, album, disc, track number, file path.
const albumOrder = "album_artist COLLATE NOCASE, album COLLATE NOCASE, disc_no, track_no, path"

// artistExpr is the name an artist is grouped and filtered by.
const artistExpr = "CASE WHEN album_artist <> '' THEN album_artist ELSE artist END"

// Tracks returns all tracks matching search (words matched against title,
// artist, album and album artist; empty means everything), in album order.
func (l *Library) Tracks(ctx context.Context, search string) ([]Track, error) {
	where, args := searchClause(search)
	return l.queryTracks(ctx, "SELECT "+trackCols+" FROM tracks"+where+" ORDER BY "+albumOrder, args...)
}

// ArtistTracks returns an artist's tracks (by album artist, or track artist
// when there is none) in album order.
func (l *Library) ArtistTracks(ctx context.Context, artist string) ([]Track, error) {
	return l.queryTracks(ctx, "SELECT "+trackCols+" FROM tracks WHERE "+artistExpr+" = ? COLLATE NOCASE OR artist = ? COLLATE NOCASE ORDER BY year, "+albumOrder, artist, artist)
}

// AlbumTracks returns an album's tracks in disc/track order.
func (l *Library) AlbumTracks(ctx context.Context, artist, album string) ([]Track, error) {
	return l.queryTracks(ctx, "SELECT "+trackCols+" FROM tracks WHERE "+artistExpr+" = ? COLLATE NOCASE AND album = ? COLLATE NOCASE ORDER BY disc_no, track_no, path", artist, album)
}

// Artists lists artists by name.
func (l *Library) Artists(ctx context.Context) ([]Artist, error) {
	rows, err := l.db.QueryContext(ctx, `
		SELECT `+artistExpr+` AS name, count(DISTINCT album), count(*)
		FROM tracks GROUP BY name COLLATE NOCASE ORDER BY name = '', name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Artist{}
	for rows.Next() {
		var a Artist
		if err := rows.Scan(&a.Name, &a.Albums, &a.Tracks); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// Albums lists albums, optionally only one artist's, by artist then album
// (or by year when filtered to one artist).
func (l *Library) Albums(ctx context.Context, artist string) ([]Album, error) {
	q := `SELECT album, ` + artistExpr + ` AS a, max(year), count(*), sum(duration), min(path)
		FROM tracks`
	var args []any
	order := " ORDER BY album = '', a COLLATE NOCASE, album COLLATE NOCASE"
	if artist != "" {
		q += " WHERE " + artistExpr + " = ? COLLATE NOCASE"
		args = append(args, artist)
		order = " ORDER BY album = '', max(year), album COLLATE NOCASE"
	}
	q += " GROUP BY album COLLATE NOCASE, a COLLATE NOCASE" + order
	rows, err := l.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Album{}
	for rows.Next() {
		var a Album
		if err := rows.Scan(&a.Title, &a.Artist, &a.Year, &a.Tracks, &a.Duration, &a.ArtPath); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (l *Library) queryTracks(ctx context.Context, q string, args ...any) ([]Track, error) {
	rows, err := l.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Track{}
	for rows.Next() {
		var t Track
		if err := rows.Scan(&t.ID, &t.Path, &t.Title, &t.Artist, &t.Album, &t.AlbumArtist, &t.Genre,
			&t.Year, &t.TrackNo, &t.DiscNo, &t.Duration); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// searchClause turns "foo bar" into a WHERE clause requiring every word to
// appear in title, artist, album or album artist.
func searchClause(search string) (string, []any) {
	words := strings.Fields(search)
	if len(words) == 0 {
		return "", nil
	}
	var conds []string
	var args []any
	for _, w := range words {
		like := "%" + escapeLike(w) + "%"
		conds = append(conds, `(title LIKE ? ESCAPE '\' OR artist LIKE ? ESCAPE '\' OR album LIKE ? ESCAPE '\' OR album_artist LIKE ? ESCAPE '\')`)
		args = append(args, like, like, like, like)
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

// isUnder reports whether path is strictly inside dir.
func isUnder(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
