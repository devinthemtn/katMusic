package library

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"time"

	"katmusic/internal/meta"
)

// Progress reports a scan's state.
type Progress struct {
	Running bool   `json:"running"`
	Folder  string `json:"folder"`
	Found   int    `json:"found"`   // audio files seen so far
	Done    int    `json:"done"`    // files whose tags have been read
	Total   int    `json:"total"`   // files that need tags read (new or changed)
	Removed int    `json:"removed"` // tracks dropped because the file is gone
}

type fileInfo struct {
	path   string
	mtime  int64
	size   int64
	probed bool // indexed with a header-read duration; only set by indexedUnder
}

// batchSize is how many tracks are written per transaction.
const batchSize = 250

// Scan indexes every library folder. Unchanged files (same mtime and size)
// are skipped; missing files are removed. progress may be nil and is called
// from the scanning goroutine.
func (l *Library) Scan(ctx context.Context, progress func(Progress)) error {
	folders, err := l.Folders()
	if err != nil {
		return err
	}
	for _, f := range folders {
		if err := l.ScanFolder(ctx, f, progress); err != nil {
			return err
		}
	}
	return nil
}

// ScanFolder indexes one library folder (or a subfolder of one).
func (l *Library) ScanFolder(ctx context.Context, dir string, progress func(Progress)) error {
	l.scanMu.Lock()
	defer l.scanMu.Unlock()

	folderID, ok, err := l.folderFor(dir)
	if err != nil || !ok {
		return err
	}
	report := func(p Progress) {
		if progress != nil {
			progress(p)
		}
	}
	p := Progress{Running: true, Folder: dir}
	report(p)
	defer func() {
		p.Running = false
		report(p)
	}()

	// 1. Walk the folder (audiobook folders inside it belong to the books).
	bookDirs, err := l.BookFolders()
	if err != nil {
		return err
	}
	var files []fileInfo
	lastReport := time.Now()
	walkErr := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == dir {
				return err
			}
			return nil // unreadable subfolder: skip it
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if d.IsDir() {
			if path != dir && (skipEntry(path, d) || slices.Contains(bookDirs, path)) {
				return filepath.SkipDir
			}
			return nil
		}
		if !meta.IsAudio(path) || skipEntry(path, d) {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() == 0 { // an empty file can't be audio
			return nil
		}
		files = append(files, fileInfo{path: path, mtime: info.ModTime().Unix(), size: info.Size()})
		p.Found = len(files)
		if time.Since(lastReport) > 200*time.Millisecond {
			lastReport = time.Now()
			report(p)
		}
		return nil
	})
	if walkErr != nil {
		return walkErr
	}

	// 2. Compare with what's indexed under dir.
	known, err := l.indexedUnder(dir)
	if err != nil {
		return err
	}
	var todo []fileInfo
	for _, f := range files {
		k, ok := known[f.path]
		changed := !ok || k.mtime != f.mtime || k.size != f.size
		// tracks indexed before durations were read from headers: once
		backfill := ok && !k.probed
		if changed || backfill {
			todo = append(todo, f)
		}
		delete(known, f.path)
	}
	// whatever is left in known no longer exists
	if len(known) > 0 {
		gone := make([]string, 0, len(known))
		for path := range known {
			gone = append(gone, path)
		}
		if err := l.deletePaths(gone); err != nil {
			return err
		}
		p.Removed = len(gone)
	}
	p.Total = len(todo)
	report(p)

	// 3. Read tags in parallel and write in batches.
	return l.readAndStore(ctx, folderID, todo, func(done int) {
		p.Done = done
		if time.Since(lastReport) > 200*time.Millisecond || done == p.Total {
			lastReport = time.Now()
			report(p)
		}
	})
}

// UpdateFiles re-indexes individual paths (used by the watcher): existing
// audio files are (re)read, missing ones are removed. Paths outside every
// library folder are ignored.
func (l *Library) UpdateFiles(ctx context.Context, paths []string) error {
	l.scanMu.Lock()
	defer l.scanMu.Unlock()
	byFolder := map[int64][]fileInfo{}
	var gone []string
	bookDirs, err := l.BookFolders()
	if err != nil {
		return err
	}
	for _, path := range paths {
		if slices.ContainsFunc(bookDirs, func(b string) bool { return path == b || isUnder(path, b) }) {
			continue
		}
		info, err := os.Stat(path)
		if err != nil {
			gone = append(gone, path)
			continue
		}
		if info.IsDir() || !meta.IsAudio(path) || info.Size() == 0 || skipPath(path) {
			continue
		}
		id, ok, err := l.folderFor(path)
		if err != nil {
			return err
		}
		if ok {
			byFolder[id] = append(byFolder[id], fileInfo{path: path, mtime: info.ModTime().Unix(), size: info.Size()})
		}
	}
	if err := l.deletePaths(gone); err != nil {
		return err
	}
	// a vanished path without an audio extension may have been a folder
	for _, path := range gone {
		if !meta.IsAudio(path) {
			if err := l.removeUnderLocked(path); err != nil {
				return err
			}
		}
	}
	for id, files := range byFolder {
		if err := l.readAndStore(ctx, id, files, nil); err != nil {
			return err
		}
	}
	return nil
}

func (l *Library) removeUnderLocked(dir string) error {
	known, err := l.indexedUnder(dir)
	if err != nil {
		return err
	}
	paths := make([]string, 0, len(known))
	for p := range known {
		paths = append(paths, p)
	}
	return l.deletePaths(paths)
}

func (l *Library) readAndStore(ctx context.Context, folderID int64, files []fileInfo, done func(int)) error {
	if len(files) == 0 {
		return nil
	}
	type result struct {
		f fileInfo
		t meta.Tags
	}
	jobs := make(chan fileInfo)
	results := make(chan result, batchSize)
	workers := min(max(2, runtime.NumCPU()), 8)
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for f := range jobs {
				results <- result{f, meta.Read(f.path)}
			}
		}()
	}
	go func() {
		defer close(jobs)
		for _, f := range files {
			select {
			case jobs <- f:
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() {
		wg.Wait()
		close(results)
	}()

	batch := make([]result, 0, batchSize)
	n := 0
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		tx, err := l.db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		stmt, err := tx.Prepare(`
			INSERT INTO tracks(path, folder_id, title, artist, album, album_artist, genre, year, track_no, disc_no, duration, mtime, size, probed)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1)
			ON CONFLICT(path) DO UPDATE SET
				folder_id = excluded.folder_id, title = excluded.title, artist = excluded.artist,
				album = excluded.album, album_artist = excluded.album_artist, genre = excluded.genre,
				year = excluded.year, track_no = excluded.track_no, disc_no = excluded.disc_no,
				-- keep a duration learned from playback when the file's headers have none
				duration = CASE WHEN excluded.duration > 0 THEN excluded.duration ELSE tracks.duration END,
				mtime = excluded.mtime, size = excluded.size, probed = 1`)
		if err != nil {
			return err
		}
		defer stmt.Close()
		for _, r := range batch {
			t := r.t
			if _, err := stmt.Exec(r.f.path, folderID, t.Title, t.Artist, t.Album, t.AlbumArtist, t.Genre,
				t.Year, t.TrackNo, t.DiscNo, t.Duration, r.f.mtime, r.f.size); err != nil {
				return err
			}
		}
		batch = batch[:0]
		return tx.Commit()
	}

	var firstErr error
	for r := range results {
		if firstErr != nil {
			continue // drain so workers can exit
		}
		batch = append(batch, r)
		n++
		if len(batch) == batchSize {
			firstErr = flush()
		}
		if done != nil {
			done(n)
		}
	}
	if firstErr != nil {
		return firstErr
	}
	if err := flush(); err != nil {
		return err
	}
	return ctx.Err()
}

// folderFor finds the library folder containing path (or equal to it).
func (l *Library) folderFor(path string) (int64, bool, error) {
	rows, err := l.db.Query("SELECT id, path FROM folders")
	if err != nil {
		return 0, false, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var dir string
		if err := rows.Scan(&id, &dir); err != nil {
			return 0, false, err
		}
		if path == dir || isUnder(path, dir) {
			return id, true, nil
		}
	}
	return 0, false, rows.Err()
}

// indexedUnder returns the indexed tracks inside dir, keyed by path.
func (l *Library) indexedUnder(dir string) (map[string]fileInfo, error) {
	// Fetch by prefix, then confirm with isUnder (LIKE prefix alone would match
	// /music2 for /music).
	prefix := escapeLike(dir) + "%"
	rows, err := l.db.Query(`SELECT path, mtime, size, probed FROM tracks WHERE path LIKE ? ESCAPE '\'`, prefix)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]fileInfo{}
	for rows.Next() {
		var f fileInfo
		if err := rows.Scan(&f.path, &f.mtime, &f.size, &f.probed); err != nil {
			return nil, err
		}
		if isUnder(f.path, dir) {
			out[f.path] = f
		}
	}
	return out, rows.Err()
}

func (l *Library) deletePaths(paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	tx, err := l.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare("DELETE FROM tracks WHERE path = ?")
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
