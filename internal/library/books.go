package library

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"katmusic/internal/meta"
)

// Audiobooks live in their own folders, apart from music. In a book folder:
//   - a directory with audio files in it is one book, its files in natural
//     order; disc folders (CD1, Disc 2, Part 3) are merged into their parent;
//   - an audio file directly in the book folder is a book by itself (an .m4b).
// Chapters come from markers inside files where there are any, otherwise each
// file is a chapter.

// Book is a row of the Audiobooks view.
type Book struct {
	ID        int64   `json:"id"`
	Path      string  `json:"path"`
	Title     string  `json:"title"`
	Author    string  `json:"author"`
	CoverPath string  `json:"coverPath"` // an audio file; /art?path= finds its cover
	Duration  float64 `json:"duration"`
	AddedAt   int64   `json:"addedAt"` // unix seconds
	Files     int     `json:"files"`
	Chapters  int     `json:"chapters"`
	// Edited is true when the user set the title or author themselves.
	Edited   bool         `json:"edited"`
	Progress BookProgress `json:"progress"`
}

// BookProgress is where a book was left off.
type BookProgress struct {
	FilePos   int     `json:"filePos"`
	Position  float64 `json:"position"` // seconds into file FilePos
	Offset    float64 `json:"offset"`   // seconds into the whole book
	Speed     float64 `json:"speed"`
	Finished  bool    `json:"finished"`
	Started   bool    `json:"started"`
	UpdatedAt int64   `json:"updatedAt"` // unix seconds, 0 if never played
}

// BookFile is one audio file of a book.
type BookFile struct {
	Path     string  `json:"path"`
	Title    string  `json:"title"`
	Duration float64 `json:"duration"`
}

// Chapter is a chapter of a book.
type Chapter struct {
	Title   string  `json:"title"`
	FilePos int     `json:"filePos"`
	Start   float64 `json:"start"`  // seconds into the file
	Length  float64 `json:"length"` // seconds
	Offset  float64 `json:"offset"` // seconds into the whole book
}

// BookDetail is a book with its files and chapters.
type BookDetail struct {
	Book
	FileList    []BookFile `json:"fileList"`
	ChapterList []Chapter  `json:"chapterList"`
}

// ChapterMark is a chapter marker found inside a file by a ChapterProber.
type ChapterMark struct {
	Title string
	Start float64
}

// ChapterProber reads a file's duration and embedded chapter markers. The
// app passes one backed by libmpv; tests pass a fake.
type ChapterProber func(path string) (duration float64, marks []ChapterMark, err error)

// BookFilter selects books for Books.
type BookFilter string

const (
	BooksAll        BookFilter = "all"
	BooksInProgress BookFilter = "inprogress"
	BooksNotStarted BookFilter = "notstarted"
	BooksFinished   BookFilter = "finished"
)

// ---- folders ----

// BookFolders lists the audiobook folders.
func (l *Library) BookFolders() ([]string, error) {
	rows, err := l.db.Query("SELECT path FROM book_folders ORDER BY path")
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

// AddBookFolder adds an audiobook folder. A folder inside an existing one is
// ignored; existing folders inside the new one are folded into it. Music
// indexed from inside it leaves the music library (music scans skip it).
func (l *Library) AddBookFolder(path string) error {
	path = filepath.Clean(path)
	existing, err := l.BookFolders()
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
	res, err := tx.Exec("INSERT INTO book_folders(path) VALUES (?)", path)
	if err != nil {
		return err
	}
	newID, _ := res.LastInsertId()
	for _, f := range existing {
		if isUnder(f, path) {
			if _, err := tx.Exec("UPDATE books SET folder_id = ? WHERE folder_id = (SELECT id FROM book_folders WHERE path = ?)", newID, f); err != nil {
				return err
			}
			if _, err := tx.Exec("DELETE FROM book_folders WHERE path = ?", f); err != nil {
				return err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	l.scanMu.Lock()
	defer l.scanMu.Unlock()
	return l.removeUnderLocked(path)
}

// RemoveBookFolder forgets an audiobook folder and its books (and their
// progress). The files are not touched.
func (l *Library) RemoveBookFolder(path string) error {
	_, err := l.db.Exec("DELETE FROM book_folders WHERE path = ?", filepath.Clean(path))
	return err
}

// ---- scanning ----

var discDir = regexp.MustCompile(`(?i)^(cd|disc|disk|part)[\s._-]*\d+$`)

// probeChaptersFor: formats that commonly carry chapter markers. Other files
// are probed only when long (a single long MP3 may have ID3 chapters).
var probeChaptersFor = map[string]bool{".m4b": true, ".m4a": true, ".mka": true, ".ogg": true, ".opus": true, ".mp4": true}

const probeLongerThan = 20 * 60 // seconds

// ScanBooks indexes every audiobook folder.
func (l *Library) ScanBooks(ctx context.Context, probe ChapterProber, progress func(Progress)) error {
	folders, err := l.BookFolders()
	if err != nil {
		return err
	}
	for _, f := range folders {
		if err := l.ScanBookFolder(ctx, f, probe, progress); err != nil {
			return err
		}
	}
	return nil
}

type bookCandidate struct {
	path  string     // book key: directory, or the single file
	files []fileInfo // natural order
}

// ScanBookFolder (re)indexes the books in one audiobook folder. Books whose
// files haven't changed are left alone; books that are gone are removed.
func (l *Library) ScanBookFolder(ctx context.Context, root string, probe ChapterProber, progress func(Progress)) error {
	l.scanMu.Lock()
	defer l.scanMu.Unlock()
	root = filepath.Clean(root)
	var folderID int64
	if err := l.db.QueryRow("SELECT id FROM book_folders WHERE path = ?", root).Scan(&folderID); err != nil {
		return err
	}
	report := func(p Progress) {
		if progress != nil {
			progress(p)
		}
	}
	p := Progress{Folder: root}

	// 1. group audio files into books
	byBook := map[string][]fileInfo{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // unreadable entries are skipped
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if d.IsDir() {
			if path != root && skipEntry(path, d) {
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
		key := bookKey(root, path)
		byBook[key] = append(byBook[key], fileInfo{path: path, mtime: info.ModTime().Unix(), size: info.Size()})
		p.Found++
		return nil
	})
	if err != nil {
		return err
	}
	books := make([]bookCandidate, 0, len(byBook))
	for key, files := range byBook {
		sort.Slice(files, func(i, j int) bool {
			ri, _ := filepath.Rel(key, files[i].path)
			rj, _ := filepath.Rel(key, files[j].path)
			return naturalLess(filepath.ToSlash(ri), filepath.ToSlash(rj))
		})
		books = append(books, bookCandidate{key, files})
	}
	sort.Slice(books, func(i, j int) bool { return books[i].path < books[j].path })

	// 2. drop books that are gone
	known, err := l.booksUnder(root)
	if err != nil {
		return err
	}
	for _, b := range books {
		delete(known, b.path)
	}
	for path := range known {
		if _, err := l.db.Exec("DELETE FROM books WHERE path = ?", path); err != nil {
			return err
		}
		p.Removed++
	}

	// 3. (re)read books whose files changed
	var todo []bookCandidate
	for _, b := range books {
		same, err := l.bookUnchanged(b)
		if err != nil {
			return err
		}
		if !same {
			todo = append(todo, b)
		}
	}
	p.Total = len(todo)
	report(p)
	for _, b := range todo {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := l.indexBook(folderID, root, b, probe); err != nil {
			return err
		}
		p.Done++
		report(p)
	}
	// titles and authors, for the whole folder: series are decided together
	_, err = l.retitleBooks(root)
	return err
}

// bookKey is the book an audio file belongs to.
func bookKey(root, file string) string {
	dir := filepath.Dir(file)
	if dir == root {
		return file // a file directly in the book folder is its own book
	}
	if discDir.MatchString(filepath.Base(dir)) && filepath.Dir(dir) != root {
		return filepath.Dir(dir)
	}
	return dir
}

func (l *Library) booksUnder(root string) (map[string]bool, error) {
	rows, err := l.db.Query(`SELECT path FROM books WHERE path LIKE ? ESCAPE '\'`, escapeLike(root)+"%")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		if isUnder(p, root) {
			out[p] = true
		}
	}
	return out, rows.Err()
}

// bookUnchanged reports whether the book is indexed with exactly these files.
func (l *Library) bookUnchanged(b bookCandidate) (bool, error) {
	rows, err := l.db.Query(`
		SELECT f.path, f.mtime, f.size FROM book_files f JOIN books k ON k.id = f.book_id
		WHERE k.path = ? ORDER BY f.position`, b.path)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	i := 0
	for rows.Next() {
		var f fileInfo
		if err := rows.Scan(&f.path, &f.mtime, &f.size); err != nil {
			return false, err
		}
		if i >= len(b.files) || b.files[i].path != f.path || b.files[i].mtime != f.mtime || b.files[i].size != f.size {
			return false, nil
		}
		i++
	}
	return i == len(b.files), rows.Err()
}

// indexBook reads one book's files and writes it, its files and chapters.
// Progress is kept: a book keeps its id across rescans.
func (l *Library) indexBook(folderID int64, root string, b bookCandidate, probe ChapterProber) error {
	type fileData struct {
		info  fileInfo
		tags  meta.Tags
		dur   float64
		marks []ChapterMark
	}
	single := len(b.files) == 1 && b.path == b.files[0].path
	data := make([]fileData, len(b.files))
	for i, f := range b.files {
		t := meta.Read(f.path)
		d := fileData{info: f, tags: t, dur: t.Duration}
		ext := strings.ToLower(filepath.Ext(f.path))
		if probe != nil && (single || probeChaptersFor[ext] || d.dur == 0 || d.dur > probeLongerThan ||
			(ext == ".mp3" && meta.HasID3Chapters(f.path))) {
			if pd, marks, err := probe(f.path); err == nil {
				if pd > 0 {
					d.dur = pd
				}
				d.marks = marks
			}
		}
		data[i] = d
	}

	// title and author: the most common tags, else names from the layout
	var albums, albumArtists, artists []string
	for _, d := range data {
		albums = append(albums, d.tags.Album)
		albumArtists = append(albumArtists, d.tags.AlbumArtist)
		artists = append(artists, d.tags.Artist)
	}
	title := mostCommon(albums)
	if title == "" && single {
		if rt, ok := rawTitle(data[0].tags, b.path); ok {
			title = rt
		}
	}
	if title == "" {
		title = strings.TrimSuffix(filepath.Base(b.path), filepath.Ext(b.path))
	}
	author := mostCommon(albumArtists)
	if author == "" {
		author = mostCommon(artists)
	}
	if author == "" {
		if parent := filepath.Dir(b.path); parent != root && isUnder(parent, root) {
			author = filepath.Base(parent) // Author/Title/… layout
		}
	}

	// chapters: markers inside files, else one per file
	var chapters []Chapter
	total := 0.0
	for i, d := range data {
		if len(d.marks) > 0 {
			for j, m := range d.marks {
				end := d.dur
				if j+1 < len(d.marks) {
					end = d.marks[j+1].Start
				}
				name := strings.TrimSpace(m.Title)
				if name == "" {
					name = "Chapter " + itoa(len(chapters)+1)
				}
				chapters = append(chapters, Chapter{Title: name, FilePos: i, Start: m.Start, Length: max(end-m.Start, 0)})
			}
		} else {
			name, ok := rawTitle(d.tags, d.info.path)
			if !ok || (name == title && len(data) > 1) {
				name = strings.TrimSuffix(filepath.Base(d.info.path), filepath.Ext(d.info.path))
			}
			chapters = append(chapters, Chapter{Title: name, FilePos: i, Start: 0, Length: d.dur})
		}
		total += d.dur
	}

	tx, err := l.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`
		INSERT INTO books(folder_id, path, title, author, tag_title, tag_author, cover_path, duration) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(path) DO UPDATE SET folder_id = excluded.folder_id,
			tag_title = excluded.tag_title, tag_author = excluded.tag_author,
			cover_path = excluded.cover_path, duration = excluded.duration`,
		folderID, b.path, title, author, title, author, b.files[0].path, total); err != nil {
		return err
	}
	var id int64
	if err := tx.QueryRow("SELECT id FROM books WHERE path = ?", b.path).Scan(&id); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM book_files WHERE book_id = ?", id); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM book_chapters WHERE book_id = ?", id); err != nil {
		return err
	}
	for i, d := range data {
		name, _ := rawTitle(d.tags, d.info.path)
		if _, err := tx.Exec("INSERT INTO book_files(book_id, position, path, title, duration, mtime, size) VALUES (?, ?, ?, ?, ?, ?, ?)",
			id, i, d.info.path, name, d.dur, d.info.mtime, d.info.size); err != nil {
			return err
		}
	}
	for i, c := range chapters {
		if _, err := tx.Exec("INSERT INTO book_chapters(book_id, idx, title, file_pos, start, length) VALUES (?, ?, ?, ?, ?, ?)",
			id, i, c.Title, c.FilePos, c.Start, c.Length); err != nil {
			return err
		}
	}
	// a book whose files changed may now be shorter: keep progress in range
	if _, err := tx.Exec("UPDATE book_progress SET file_pos = 0, position = 0 WHERE book_id = ? AND file_pos >= ?", id, len(data)); err != nil {
		return err
	}
	return tx.Commit()
}

// rawTitle is the file's title tag, if it has one (meta.Read falls back to
// the file name, which ok=false reports).
func rawTitle(t meta.Tags, path string) (string, bool) {
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if t.Title == "" || t.Title == base {
		return base, false
	}
	return t.Title, true
}

func mostCommon(vals []string) string {
	count := map[string]int{}
	best, n := "", 0
	for _, v := range vals {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		count[v]++
		if count[v] > n {
			best, n = v, count[v]
		}
	}
	return best
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

// naturalLess compares strings with digit runs as numbers, case-insensitively:
// "Chapter 2" < "Chapter 10", "cd1/03" < "CD2/01".
func naturalLess(a, b string) bool {
	ar, br := []rune(strings.ToLower(a)), []rune(strings.ToLower(b))
	i, j := 0, 0
	for i < len(ar) && j < len(br) {
		if unicode.IsDigit(ar[i]) && unicode.IsDigit(br[j]) {
			si := i
			for i < len(ar) && unicode.IsDigit(ar[i]) {
				i++
			}
			sj := j
			for j < len(br) && unicode.IsDigit(br[j]) {
				j++
			}
			na := strings.TrimLeft(string(ar[si:i]), "0")
			nb := strings.TrimLeft(string(br[sj:j]), "0")
			if len(na) != len(nb) {
				return len(na) < len(nb)
			}
			if na != nb {
				return na < nb
			}
			continue
		}
		if ar[i] != br[j] {
			return ar[i] < br[j]
		}
		i++
		j++
	}
	return len(ar)-i < len(br)-j
}

// ---- queries ----

const bookCols = `b.id, b.path, b.title, b.author, b.cover_path, b.duration, b.added_at,
	(SELECT count(*) FROM book_files f WHERE f.book_id = b.id),
	(SELECT count(*) FROM book_chapters c WHERE c.book_id = b.id),
	coalesce(p.file_pos, 0), coalesce(p.position, 0),
	coalesce((SELECT sum(f.duration) FROM book_files f WHERE f.book_id = b.id AND f.position < p.file_pos), 0) + coalesce(p.position, 0),
	coalesce(p.speed, 1), coalesce(p.finished, 0), coalesce(p.updated_at, 0),
	b.user_title <> '' OR b.user_author <> ''`

func scanBook(s interface{ Scan(...any) error }) (Book, error) {
	var b Book
	err := s.Scan(&b.ID, &b.Path, &b.Title, &b.Author, &b.CoverPath, &b.Duration, &b.AddedAt, &b.Files, &b.Chapters,
		&b.Progress.FilePos, &b.Progress.Position, &b.Progress.Offset, &b.Progress.Speed, &b.Progress.Finished, &b.Progress.UpdatedAt, &b.Edited)
	b.Progress.Started = b.Progress.Offset > 0 || b.Progress.Finished
	return b, err
}

// Books lists books, filtered, matching search (title or author), by title.
func (l *Library) Books(filter BookFilter, search string) ([]Book, error) {
	where := []string{"1"}
	var args []any
	switch filter {
	case BooksInProgress:
		where = append(where, "coalesce(p.finished, 0) = 0 AND (coalesce(p.file_pos, 0) > 0 OR coalesce(p.position, 0) > 0)")
	case BooksNotStarted:
		where = append(where, "coalesce(p.finished, 0) = 0 AND coalesce(p.file_pos, 0) = 0 AND coalesce(p.position, 0) = 0")
	case BooksFinished:
		where = append(where, "coalesce(p.finished, 0) = 1")
	}
	if s := strings.TrimSpace(search); s != "" {
		like := "%" + escapeLike(s) + "%"
		where = append(where, `(b.title LIKE ? ESCAPE '\' OR b.author LIKE ? ESCAPE '\')`)
		args = append(args, like, like)
	}
	return l.queryBooks("SELECT "+bookCols+" FROM books b LEFT JOIN book_progress p ON p.book_id = b.id WHERE "+
		strings.Join(where, " AND ")+" ORDER BY b.title COLLATE NOCASE, b.path", args...)
}

// ContinueListening lists started, unfinished books, most recently played first.
func (l *Library) ContinueListening(limit int) ([]Book, error) {
	return l.queryBooks("SELECT "+bookCols+` FROM books b JOIN book_progress p ON p.book_id = b.id
		WHERE p.finished = 0 AND (p.file_pos > 0 OR p.position > 0)
		ORDER BY p.updated_at DESC, b.id DESC LIMIT ?`, limit)
}

func (l *Library) queryBooks(q string, args ...any) ([]Book, error) {
	rows, err := l.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Book{}
	for rows.Next() {
		b, err := scanBook(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// BookByID returns a book with its files and chapters.
func (l *Library) BookByID(id int64) (BookDetail, error) {
	b, err := scanBook(l.db.QueryRow("SELECT "+bookCols+" FROM books b LEFT JOIN book_progress p ON p.book_id = b.id WHERE b.id = ?", id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return BookDetail{}, os.ErrNotExist
		}
		return BookDetail{}, err
	}
	d := BookDetail{Book: b, FileList: []BookFile{}, ChapterList: []Chapter{}}
	rows, err := l.db.Query("SELECT path, title, duration FROM book_files WHERE book_id = ? ORDER BY position", id)
	if err != nil {
		return d, err
	}
	var durations []float64
	for rows.Next() {
		var f BookFile
		if err := rows.Scan(&f.Path, &f.Title, &f.Duration); err != nil {
			rows.Close()
			return d, err
		}
		d.FileList = append(d.FileList, f)
		durations = append(durations, f.Duration)
	}
	rows.Close()
	rows, err = l.db.Query("SELECT title, file_pos, start, length FROM book_chapters WHERE book_id = ? ORDER BY idx", id)
	if err != nil {
		return d, err
	}
	defer rows.Close()
	for rows.Next() {
		var c Chapter
		if err := rows.Scan(&c.Title, &c.FilePos, &c.Start, &c.Length); err != nil {
			return d, err
		}
		c.Offset = BookOffset(durations, c.FilePos, c.Start)
		d.ChapterList = append(d.ChapterList, c)
	}
	return d, rows.Err()
}

// BookForFile returns the id of the book containing path, if any.
func (l *Library) BookForFile(path string) (int64, bool) {
	var id int64
	err := l.db.QueryRow("SELECT book_id FROM book_files WHERE path = ? LIMIT 1", path).Scan(&id)
	return id, err == nil
}

// SaveBookProgress records where a book was left off (and its speed).
func (l *Library) SaveBookProgress(id int64, filePos int, pos, speed float64) error {
	_, err := l.db.Exec(`
		INSERT INTO book_progress(book_id, file_pos, position, speed, updated_at) VALUES (?, ?, ?, ?, unixepoch())
		ON CONFLICT(book_id) DO UPDATE SET file_pos = excluded.file_pos, position = excluded.position,
			speed = excluded.speed, updated_at = excluded.updated_at`, id, filePos, max(pos, 0), speed)
	return err
}

// SetBookSpeed sets a book's playback speed without touching its position.
func (l *Library) SetBookSpeed(id int64, speed float64) error {
	_, err := l.db.Exec(`
		INSERT INTO book_progress(book_id, speed) VALUES (?, ?)
		ON CONFLICT(book_id) DO UPDATE SET speed = excluded.speed`, id, speed)
	return err
}

// SetBookFinished marks a book finished (rewound to the start, so it can be
// listened to again) or not finished.
func (l *Library) SetBookFinished(id int64, finished bool) error {
	_, err := l.db.Exec(`
		INSERT INTO book_progress(book_id, finished, updated_at) VALUES (?, ?, unixepoch())
		ON CONFLICT(book_id) DO UPDATE SET finished = excluded.finished, updated_at = excluded.updated_at,
			file_pos = CASE WHEN excluded.finished THEN 0 ELSE file_pos END,
			position = CASE WHEN excluded.finished THEN 0 ELSE position END`, id, finished)
	return err
}
