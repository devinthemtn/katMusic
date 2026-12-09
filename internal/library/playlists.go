package library

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// Playlist summarises a playlist.
type Playlist struct {
	ID       int64   `json:"id"`
	Name     string  `json:"name"`
	Tracks   int     `json:"tracks"`
	Duration float64 `json:"duration"`
}

// Item is one playlist entry. Tags come from the library when the file is
// indexed, otherwise from what was stored when it was added.
type Item struct {
	Path     string  `json:"path"`
	Title    string  `json:"title"`
	Artist   string  `json:"artist"`
	Album    string  `json:"album"`
	Duration float64 `json:"duration"`
	// InLibrary is false for files the library doesn't know (they may still play).
	InLibrary bool `json:"inLibrary"`
}

// ErrNoPlaylist is returned for an unknown playlist id.
var ErrNoPlaylist = errors.New("playlist not found")

// Playlists lists playlists by name.
func (l *Library) Playlists(ctx context.Context) ([]Playlist, error) {
	rows, err := l.db.QueryContext(ctx, `
		SELECT p.id, p.name, count(i.position),
		       coalesce(sum(CASE WHEN t.duration > 0 THEN t.duration ELSE i.duration END), 0)
		FROM playlists p
		LEFT JOIN playlist_items i ON i.playlist_id = p.id
		LEFT JOIN tracks t ON t.path = i.path
		GROUP BY p.id ORDER BY p.name COLLATE NOCASE, p.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Playlist{}
	for rows.Next() {
		var p Playlist
		if err := rows.Scan(&p.ID, &p.Name, &p.Tracks, &p.Duration); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// CreatePlaylist makes an empty playlist. A blank name becomes "New playlist".
func (l *Library) CreatePlaylist(name string) (int64, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "New playlist"
	}
	res, err := l.db.Exec("INSERT INTO playlists(name) VALUES (?)", name)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// RenamePlaylist changes a playlist's name.
func (l *Library) RenamePlaylist(id int64, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("a playlist needs a name")
	}
	return l.execOne("UPDATE playlists SET name = ?, updated_at = unixepoch() WHERE id = ?", name, id)
}

// DeletePlaylist removes a playlist and its items.
func (l *Library) DeletePlaylist(id int64) error {
	return l.execOne("DELETE FROM playlists WHERE id = ?", id)
}

// PlaylistName returns a playlist's name.
func (l *Library) PlaylistName(id int64) (string, error) {
	var name string
	err := l.db.QueryRow("SELECT name FROM playlists WHERE id = ?", id).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNoPlaylist
	}
	return name, err
}

// PlaylistItems returns a playlist's entries in order.
func (l *Library) PlaylistItems(ctx context.Context, id int64) ([]Item, error) {
	if _, err := l.PlaylistName(id); err != nil {
		return nil, err
	}
	rows, err := l.db.QueryContext(ctx, `
		SELECT i.path,
		       coalesce(t.title, i.title), coalesce(t.artist, i.artist), coalesce(t.album, i.album),
		       CASE WHEN t.duration > 0 THEN t.duration ELSE i.duration END,
		       t.id IS NOT NULL
		FROM playlist_items i LEFT JOIN tracks t ON t.path = i.path
		WHERE i.playlist_id = ? ORDER BY i.position`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Item{}
	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.Path, &it.Title, &it.Artist, &it.Album, &it.Duration, &it.InLibrary); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// AddToPlaylist appends items.
func (l *Library) AddToPlaylist(id int64, items []Item) error {
	return l.editItems(id, func(cur []Item) []Item { return append(cur, items...) })
}

// SetPlaylistItems replaces a playlist's contents.
func (l *Library) SetPlaylistItems(id int64, items []Item) error {
	return l.editItems(id, func([]Item) []Item { return items })
}

// RemoveFromPlaylist deletes the entries at the given positions.
func (l *Library) RemoveFromPlaylist(id int64, positions []int) error {
	drop := map[int]bool{}
	for _, p := range positions {
		drop[p] = true
	}
	return l.editItems(id, func(cur []Item) []Item {
		out := cur[:0]
		for i, it := range cur {
			if !drop[i] {
				out = append(out, it)
			}
		}
		return out
	})
}

// MovePlaylistItem moves the entry at from so that it ends up at index to.
func (l *Library) MovePlaylistItem(id int64, from, to int) error {
	return l.editItems(id, func(cur []Item) []Item {
		if from < 0 || from >= len(cur) || from == to {
			return cur
		}
		to = max(0, min(to, len(cur)-1))
		it := cur[from]
		cur = append(cur[:from], cur[from+1:]...)
		cur = append(cur[:to], append([]Item{it}, cur[to:]...)...)
		return cur
	})
}

// editItems loads the stored rows (not the library-joined view), applies f
// and writes the result back with fresh positions. Playlists are small enough
// that rewriting them is simpler than shifting positions in place.
func (l *Library) editItems(id int64, f func([]Item) []Item) error {
	tx, err := l.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRow("SELECT count(*) FROM playlists WHERE id = ?", id).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return ErrNoPlaylist
	}
	rows, err := tx.Query("SELECT path, title, artist, album, duration FROM playlist_items WHERE playlist_id = ? ORDER BY position", id)
	if err != nil {
		return err
	}
	var cur []Item
	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.Path, &it.Title, &it.Artist, &it.Album, &it.Duration); err != nil {
			rows.Close()
			return err
		}
		cur = append(cur, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	next := f(cur)

	if _, err := tx.Exec("DELETE FROM playlist_items WHERE playlist_id = ?", id); err != nil {
		return err
	}
	stmt, err := tx.Prepare("INSERT INTO playlist_items(playlist_id, position, path, title, artist, album, duration) VALUES (?, ?, ?, ?, ?, ?, ?)")
	if err != nil {
		return err
	}
	defer stmt.Close()
	for i, it := range next {
		if it.Path == "" {
			continue
		}
		if _, err := stmt.Exec(id, i, it.Path, it.Title, it.Artist, it.Album, it.Duration); err != nil {
			return err
		}
	}
	if _, err := tx.Exec("UPDATE playlists SET updated_at = unixepoch() WHERE id = ?", id); err != nil {
		return err
	}
	return tx.Commit()
}

func (l *Library) execOne(q string, args ...any) error {
	res, err := l.db.Exec(q, args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNoPlaylist
	}
	return nil
}
