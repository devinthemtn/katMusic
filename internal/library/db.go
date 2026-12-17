// Package library keeps an index of the user's music folders in SQLite:
// scanning, watching for changes and querying tracks, artists and albums.
package library

import (
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite"
)

// migrations are applied in order; PRAGMA user_version records how many ran.
var migrations = []string{
	// 1: folders and tracks
	`CREATE TABLE folders (
		id   INTEGER PRIMARY KEY,
		path TEXT NOT NULL UNIQUE
	);
	CREATE TABLE tracks (
		id           INTEGER PRIMARY KEY,
		path         TEXT NOT NULL UNIQUE,
		folder_id    INTEGER NOT NULL REFERENCES folders(id) ON DELETE CASCADE,
		title        TEXT NOT NULL DEFAULT '',
		artist       TEXT NOT NULL DEFAULT '',
		album        TEXT NOT NULL DEFAULT '',
		album_artist TEXT NOT NULL DEFAULT '',
		genre        TEXT NOT NULL DEFAULT '',
		year         INTEGER NOT NULL DEFAULT 0,
		track_no     INTEGER NOT NULL DEFAULT 0,
		disc_no      INTEGER NOT NULL DEFAULT 0,
		duration     REAL NOT NULL DEFAULT 0,
		mtime        INTEGER NOT NULL DEFAULT 0,
		size         INTEGER NOT NULL DEFAULT 0,
		added_at     INTEGER NOT NULL DEFAULT (unixepoch())
	);
	CREATE INDEX tracks_folder ON tracks(folder_id);
	CREATE INDEX tracks_artist ON tracks(artist COLLATE NOCASE);
	CREATE INDEX tracks_album ON tracks(album_artist COLLATE NOCASE, album COLLATE NOCASE);`,

	// 2: playlists. Items keep the path plus the tags known when added, so a
	// playlist can hold files outside the library (or that have since moved).
	`CREATE TABLE playlists (
		id         INTEGER PRIMARY KEY,
		name       TEXT NOT NULL,
		created_at INTEGER NOT NULL DEFAULT (unixepoch()),
		updated_at INTEGER NOT NULL DEFAULT (unixepoch())
	);
	CREATE TABLE playlist_items (
		playlist_id INTEGER NOT NULL REFERENCES playlists(id) ON DELETE CASCADE,
		position    INTEGER NOT NULL,
		path        TEXT NOT NULL,
		title       TEXT NOT NULL DEFAULT '',
		artist      TEXT NOT NULL DEFAULT '',
		album       TEXT NOT NULL DEFAULT '',
		duration    REAL NOT NULL DEFAULT 0,
		PRIMARY KEY (playlist_id, position)
	);`,
	// 3: durations are read from file headers during the scan. probed marks
	// tracks read since then, so older rows are re-read once to fill them in.
	`ALTER TABLE tracks ADD COLUMN probed INTEGER NOT NULL DEFAULT 0;`,
	// 4: audiobooks, kept apart from music: their own folders, books made of
	// files, chapters flattened across a book's files, and where each book
	// was left off.
	`CREATE TABLE book_folders (
		id   INTEGER PRIMARY KEY,
		path TEXT NOT NULL UNIQUE
	);
	CREATE TABLE books (
		id         INTEGER PRIMARY KEY,
		folder_id  INTEGER NOT NULL REFERENCES book_folders(id) ON DELETE CASCADE,
		path       TEXT NOT NULL UNIQUE, -- the book's directory, or its only file
		title      TEXT NOT NULL DEFAULT '',
		author     TEXT NOT NULL DEFAULT '',
		cover_path TEXT NOT NULL DEFAULT '', -- an audio file; /art finds its cover
		duration   REAL NOT NULL DEFAULT 0,
		added_at   INTEGER NOT NULL DEFAULT (unixepoch())
	);
	CREATE TABLE book_files (
		book_id  INTEGER NOT NULL REFERENCES books(id) ON DELETE CASCADE,
		position INTEGER NOT NULL,
		path     TEXT NOT NULL,
		title    TEXT NOT NULL DEFAULT '',
		duration REAL NOT NULL DEFAULT 0,
		mtime    INTEGER NOT NULL,
		size     INTEGER NOT NULL,
		PRIMARY KEY (book_id, position)
	);
	CREATE INDEX book_files_path ON book_files(path);
	CREATE TABLE book_chapters (
		book_id  INTEGER NOT NULL REFERENCES books(id) ON DELETE CASCADE,
		idx      INTEGER NOT NULL,
		title    TEXT NOT NULL DEFAULT '',
		file_pos INTEGER NOT NULL, -- which book_files row
		start    REAL NOT NULL,    -- seconds into that file
		length   REAL NOT NULL,
		PRIMARY KEY (book_id, idx)
	);
	CREATE TABLE book_progress (
		book_id    INTEGER PRIMARY KEY REFERENCES books(id) ON DELETE CASCADE,
		file_pos   INTEGER NOT NULL DEFAULT 0,
		position   REAL NOT NULL DEFAULT 0,
		speed      REAL NOT NULL DEFAULT 1,
		finished   INTEGER NOT NULL DEFAULT 0,
		updated_at INTEGER NOT NULL DEFAULT (unixepoch())
	);`,
	// 5: book titles and authors as the tags give them, and as the user set
	// them; title and author are then what's shown (see booktitles.go)
	`ALTER TABLE books ADD COLUMN tag_title TEXT NOT NULL DEFAULT '';
	ALTER TABLE books ADD COLUMN tag_author TEXT NOT NULL DEFAULT '';
	ALTER TABLE books ADD COLUMN user_title TEXT NOT NULL DEFAULT '';
	ALTER TABLE books ADD COLUMN user_author TEXT NOT NULL DEFAULT '';
	UPDATE books SET tag_title = title, tag_author = author;`,
	// 6: starred songs, by path so a star survives rescans (and a file
	// leaving and coming back)
	`CREATE TABLE favorites (
		path     TEXT PRIMARY KEY,
		added_at INTEGER NOT NULL DEFAULT (unixepoch())
	);`,
	// 7: per-song volume adjustments in dB, by path like favorites. Songs
	// played at normal volume have no row.
	`CREATE TABLE track_gain (
		path TEXT PRIMARY KEY,
		gain REAL NOT NULL
	);`,
}

// Open opens (creating if needed) the library database at path and migrates it.
func Open(path string) (*sql.DB, error) {
	// A plain path (not a file: URI) so Windows drive letters work as-is.
	dsn := path +
		"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// One writer at a time; SQLite serialises writes anyway and this avoids
	// SQLITE_BUSY between the scanner and the watcher.
	db.SetMaxOpenConns(1)
	if err := migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func migrate(db *sql.DB) error {
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	for i := version; i < len(migrations); i++ {
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(migrations[i]); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
		if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", i+1)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}
