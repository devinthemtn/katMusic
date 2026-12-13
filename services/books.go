package services

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"katmusic/internal/library"
	"katmusic/internal/player"
	"katmusic/internal/queue"
)

// Events about audiobooks.
const (
	EventBooksChanged = "books:changed"  // books, folders or finished marks changed
	EventBooksScan    = "books:scan"     // scan progress
	EventBookProgress = "books:progress" // where the playing book is, on each save
)

const (
	bookSaveEvery   = 5 * time.Second
	bookRewindAfter = 10 * time.Minute // a resume after this long…
	bookRewind      = 5.0              // …starts this many seconds earlier
)

// BookProgressEvent tells the views where the playing book is.
type BookProgressEvent struct {
	ID       int64   `json:"id"`
	FilePos  int     `json:"filePos"`
	Position float64 `json:"position"`
	Offset   float64 `json:"offset"`
}

// BookService is the audiobook API: books in their own folders, chapters,
// and a saved position per book. Playback goes through the PlayerService,
// which hands chapter navigation back here while a book plays.
type BookService struct {
	libs *LibraryService
	ps   *PlayerService

	lib     *library.Library
	ctx     context.Context
	cancel  context.CancelFunc
	watcher *library.Watcher

	proberMu sync.Mutex
	prober   *player.Prober

	mu       sync.Mutex
	cur      *playingBook
	closed   bool
	scans    int
	progress library.Progress
}

// playingBook is the book that is the player's context.
// Its fields that change (durs, finished, paused, …) are guarded by
// BookService.mu; durs is replaced, never changed in place, so a snapshot
// taken under the lock stays valid.
type playingBook struct {
	id       int64
	files    []library.BookFile
	durs     []float64
	chapters []library.Chapter
	finished bool // played to the end: don't save a position over it
	// the chapter last jumped to: seeks can land a little before a chapter's
	// start, which shouldn't count as still being in the one before
	jumped int

	lastSave time.Time
	lastFile int
	playing  bool // last status: playing (not paused, not stopped)
	paused   bool
	// right after a jump to another file the player still reports the old
	// position for a moment; until then, this is where we are
	pendFile  int
	pendPos   float64
	pendUntil time.Time
}

// NewBookService creates the service. Call AttachBooks with it before the
// app runs.
func NewBookService(libs *LibraryService, ps *PlayerService) *BookService {
	return &BookService{libs: libs, ps: ps}
}

// ServiceStartup uses the library's database (so the BookService must be
// registered after the LibraryService), watches the book folders, rescans
// them, and picks up a book that was playing when the app last quit.
func (b *BookService) ServiceStartup(context.Context, application.ServiceOptions) error {
	b.lib = b.libs.lib
	if b.lib == nil {
		return fmt.Errorf("audiobooks: the library isn't open")
	}
	b.ctx, b.cancel = context.WithCancel(context.Background())
	if w, err := b.lib.WatchBooks(b.ctx, b.probe, func() { emit(EventBooksChanged, nil) }); err != nil {
		slog.Warn("audiobook folder watching disabled", "err", err)
	} else {
		b.watcher = w
	}
	if id, ok := bookID(b.ps.context()); ok {
		if err := b.load(id); err != nil {
			slog.Warn("restoring the audiobook", "id", id, "err", err)
			b.ps.leaveBook()
		}
	}
	b.Rescan()
	return nil
}

// ServiceShutdown saves the playing book's position (before the library's
// database closes: services shut down in reverse order).
func (b *BookService) ServiceShutdown() error {
	b.save()
	b.mu.Lock()
	b.closed = true
	b.mu.Unlock()
	if b.cancel != nil {
		b.cancel()
	}
	if b.watcher != nil {
		b.watcher.Close()
	}
	b.proberMu.Lock()
	if b.prober != nil {
		b.prober.Close()
		b.prober = nil
	}
	b.proberMu.Unlock()
	return nil
}

// ---- folders and scanning (exposed) ----

// Folders lists the audiobook folders.
func (b *BookService) Folders() ([]string, error) { return b.lib.BookFolders() }

// ChooseFolder asks for a folder and adds it. Returns it, or "" if cancelled.
func (b *BookService) ChooseFolder() (string, error) {
	dir, err := application.Get().Dialog.OpenFile().
		SetTitle("Add audiobook folder").
		CanChooseFiles(false).
		CanChooseDirectories(true).
		PromptForSingleSelection()
	if err != nil || dir == "" {
		return "", err
	}
	return dir, b.AddFolder(dir)
}

// AddFolder adds an audiobook folder and scans it in the background.
func (b *BookService) AddFolder(dir string) error {
	dir = filepath.Clean(dir)
	info, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a folder", dir)
	}
	if err := b.lib.AddBookFolder(dir); err != nil {
		return err
	}
	if b.watcher != nil {
		b.watcher.AddFolder(dir)
	}
	emit(EventBooksChanged, nil)
	emit(EventLibraryChanged, nil) // its files may have left the music library
	b.runScan(func(ctx context.Context, p func(library.Progress)) error {
		return b.lib.ScanBookFolder(ctx, dir, b.probe, p)
	})
	return nil
}

// RemoveFolder forgets an audiobook folder, its books and their progress.
func (b *BookService) RemoveFolder(dir string) error {
	if b.watcher != nil {
		b.watcher.RemoveFolder(dir)
	}
	if err := b.lib.RemoveBookFolder(dir); err != nil {
		return err
	}
	emit(EventBooksChanged, nil)
	b.libs.Rescan() // inside a music folder, its files are music again
	return nil
}

// Rescan re-indexes every audiobook folder in the background.
func (b *BookService) Rescan() {
	b.runScan(func(ctx context.Context, p func(library.Progress)) error {
		return b.lib.ScanBooks(ctx, b.probe, p)
	})
}

// ScanStatus returns the audiobook scan progress.
func (b *BookService) ScanStatus() library.Progress {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.progress
}

// ---- books (exposed) ----

// Books lists books: filter is all, inprogress, notstarted or finished.
func (b *BookService) Books(filter string, search string) ([]library.Book, error) {
	return b.lib.Books(library.BookFilter(filter), search)
}

// Authors lists books (filter and search as for Books) by author, then by
// series, for the Audiobooks view's Authors list.
func (b *BookService) Authors(filter string, search string) ([]library.AuthorShelf, error) {
	return b.lib.Authors(library.BookFilter(filter), search)
}

// ContinueListening lists started, unfinished books, most recent first.
func (b *BookService) ContinueListening() ([]library.Book, error) {
	return b.lib.ContinueListening(12)
}

// Book returns a book with its files and chapters.
func (b *BookService) Book(id int64) (library.BookDetail, error) { return b.lib.BookByID(id) }

// Current returns the id of the book playing (or paused), 0 if none.
func (b *BookService) Current() int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.cur == nil {
		return 0
	}
	return b.cur.id
}

// Play resumes a book where it was left off. After a long break it starts
// a few seconds earlier, to pick up the thread.
func (b *BookService) Play(id int64) error {
	// the book that's loaded just resumes, unless it played to the end:
	// then it starts again from the beginning, below
	b.mu.Lock()
	loaded := b.cur != nil && b.cur.id == id && !b.cur.finished
	b.mu.Unlock()
	if loaded {
		return b.ps.Play()
	}
	d, err := b.lib.BookByID(id)
	if err != nil {
		return err
	}
	p := d.Progress
	if p.Finished || !p.Started {
		return b.playAt(d, 0, 0)
	}
	filePos, pos := p.FilePos, p.Position
	if p.UpdatedAt > 0 && time.Since(time.Unix(p.UpdatedAt, 0)) > bookRewindAfter {
		filePos, pos = library.BookLocate(fileDurations(d.FileList), p.Offset-bookRewind)
	}
	return b.playAt(d, filePos, pos)
}

// PlayFromStart plays a book from the beginning.
func (b *BookService) PlayFromStart(id int64) error {
	d, err := b.lib.BookByID(id)
	if err != nil {
		return err
	}
	return b.playAt(d, 0, 0)
}

// PlayChapter plays chapter idx of a book.
func (b *BookService) PlayChapter(id int64, idx int) error {
	b.mu.Lock()
	cur := b.cur
	b.mu.Unlock()
	if cur != nil && cur.id == id {
		if idx < 0 || idx >= len(cur.chapters) {
			return fmt.Errorf("no chapter %d", idx)
		}
		if err := b.jumpToChapter(cur, idx); err != nil {
			return err
		}
		return b.ps.Play()
	}
	d, err := b.lib.BookByID(id)
	if err != nil {
		return err
	}
	if idx < 0 || idx >= len(d.ChapterList) {
		return fmt.Errorf("no chapter %d", idx)
	}
	c := d.ChapterList[idx]
	if err := b.playAt(d, c.FilePos, c.Start); err != nil {
		return err
	}
	b.mu.Lock()
	if b.cur != nil && b.cur.id == id {
		b.cur.jumped = idx
	}
	b.mu.Unlock()
	return nil
}

// SetSpeed sets a book's playback speed (0.5–3), remembered for that book.
func (b *BookService) SetSpeed(id int64, speed float64) error {
	speed = max(0.5, min(3, speed))
	if err := b.lib.SetBookSpeed(id, speed); err != nil {
		return err
	}
	if b.Current() == id {
		return b.ps.p.SetSpeed(speed)
	}
	emit(EventBooksChanged, nil)
	return nil
}

// MarkFinished marks a book finished (rewound for a re-listen) or not.
func (b *BookService) MarkFinished(id int64, finished bool) error {
	b.mu.Lock()
	if b.cur != nil && b.cur.id == id {
		b.cur.finished = finished
	}
	b.mu.Unlock()
	if err := b.lib.SetBookFinished(id, finished); err != nil {
		return err
	}
	emit(EventBooksChanged, nil)
	return nil
}

// SetNames sets a book's title and author as the user wants them, kept
// across rescans. Empty values go back to the automatic names.
func (b *BookService) SetNames(id int64, title, author string) error {
	if err := b.lib.SetBookNames(id, title, author); err != nil {
		return err
	}
	emit(EventBooksChanged, nil)
	return nil
}

// ---- book control: called by the PlayerService (via bookHooks) while a book plays ----

// durations returns cur's file durations (a snapshot: see playingBook).
func (b *BookService) durations(cur *playingBook) []float64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return cur.durs
}

// chapterAt is the chapter playing at (filePos, pos): the one just jumped
// to while still within a second of its start, else by position.
func (b *BookService) chapterAt(cur *playingBook, filePos int, pos float64) int {
	b.mu.Lock()
	j := cur.jumped
	b.mu.Unlock()
	if j >= 0 && j < len(cur.chapters) {
		if c := cur.chapters[j]; c.FilePos == filePos && math.Abs(pos-c.Start) < 1 {
			return j
		}
	}
	return library.ChapterAt(cur.chapters, filePos, pos)
}

// jumpToChapter seeks to the start of chapter i and remembers it.
func (b *BookService) jumpToChapter(cur *playingBook, i int) error {
	b.mu.Lock()
	cur.jumped = i
	b.mu.Unlock()
	c := cur.chapters[i]
	return b.seekTo(c.FilePos, c.Start)
}

// nextChapter jumps to the start of the next chapter.
func (b *BookService) nextChapter() error {
	cur, filePos, pos, ok := b.where()
	if !ok {
		return nil
	}
	i := b.chapterAt(cur, filePos, pos)
	if i < 0 || i+1 >= len(cur.chapters) {
		return nil
	}
	return b.jumpToChapter(cur, i+1)
}

// prevChapter goes to the start of the chapter, or to the previous one if
// already within its first 3 seconds.
func (b *BookService) prevChapter() error {
	cur, filePos, pos, ok := b.where()
	if !ok {
		return nil
	}
	i := b.chapterAt(cur, filePos, pos)
	if i < 0 {
		return nil
	}
	if c := cur.chapters[i]; c.FilePos == filePos && pos-c.Start < 3 && i > 0 {
		i--
	}
	return b.jumpToChapter(cur, i)
}

// skipBy moves offset seconds through the book, across its files.
func (b *BookService) skipBy(offset float64) error {
	cur, filePos, pos, ok := b.where()
	if !ok {
		return nil
	}
	durs := b.durations(cur)
	total := 0.0
	for _, d := range durs {
		total += d
	}
	target := library.BookOffset(durs, filePos, pos) + offset
	target = max(0, min(target, total-1))
	f, p := library.BookLocate(durs, target)
	b.mu.Lock()
	cur.jumped = -1
	b.mu.Unlock()
	return b.seekTo(f, p)
}

// chapterRemaining is the media time left in the current chapter.
func (b *BookService) chapterRemaining() (left float64, fileEnd, ok bool) {
	cur, filePos, pos, ok := b.where()
	if !ok {
		return 0, false, false
	}
	i := b.chapterAt(cur, filePos, pos)
	if i < 0 {
		return 0, false, false
	}
	c := cur.chapters[i]
	fileEnd = i+1 >= len(cur.chapters) || cur.chapters[i+1].FilePos != c.FilePos
	end := c.Start + c.Length
	if fileEnd || c.Length <= 0 {
		end = b.durations(cur)[c.FilePos]
	}
	if end <= 0 {
		return 0, false, false
	}
	return end - pos, fileEnd, true
}

// ended marks the book finished: its last file played to the end.
func (b *BookService) ended() {
	b.mu.Lock()
	cur := b.cur
	if cur != nil {
		cur.finished = true
	}
	b.mu.Unlock()
	if cur == nil {
		return
	}
	if err := b.lib.SetBookFinished(cur.id, true); err != nil {
		slog.Warn("marking the book finished", "err", err)
	}
	emit(EventBooksChanged, nil)
}

// save records where the playing book is.
func (b *BookService) save() {
	cur, filePos, pos, ok := b.where()
	if !ok {
		return
	}
	b.mu.Lock()
	skip := b.closed || cur.finished || b.lib == nil
	durs := cur.durs
	b.mu.Unlock()
	if skip {
		return
	}
	speed := b.ps.p.Status().Speed
	if speed <= 0 {
		speed = 1
	}
	if err := b.lib.SaveBookProgress(cur.id, filePos, pos, speed); err != nil {
		slog.Warn("saving the book position", "err", err)
		return
	}
	emit(EventBookProgress, BookProgressEvent{cur.id, filePos, pos, library.BookOffset(durs, filePos, pos)})
}

// leave saves and forgets the playing book: music is taking over.
func (b *BookService) leave() {
	b.save()
	b.mu.Lock()
	b.cur = nil
	b.mu.Unlock()
	emit(EventBooksChanged, nil)
}

// ---- player updates (via bookHooks): keep the position saved ----

// playerStatus saves when the book is paused and learns file lengths.
func (b *BookService) playerStatus(np NowPlaying) {
	b.mu.Lock()
	cur := b.cur
	if cur == nil || np.Context != bookContext(cur.id) {
		b.mu.Unlock()
		return
	}
	if np.Track != nil && np.Duration > 0 {
		for i, f := range cur.files {
			if f.Path == np.Track.Path && cur.durs[i] <= 0 {
				durs := append([]float64(nil), cur.durs...) // copy on write
				durs[i] = np.Duration
				cur.durs = durs
			}
		}
	}
	pausedNow := np.Paused && !cur.paused
	cur.paused = np.Paused
	playing := !np.Paused && !np.Idle && np.Path != ""
	// listening again to a finished book (e.g. one restored at startup): only
	// on a real start, not the last status changes as the book ends
	relisten := cur.finished && playing && !cur.playing
	cur.playing = playing
	if relisten {
		cur.finished = false
	}
	id := cur.id
	b.mu.Unlock()
	if relisten {
		go func() {
			if err := b.lib.SetBookFinished(id, false); err == nil {
				emit(EventBooksChanged, nil)
			}
		}()
	}
	if pausedNow {
		go b.save()
	}
}

// playerPosition saves every few seconds and whenever the file changes.
func (b *BookService) playerPosition(Position) {
	b.mu.Lock()
	cur := b.cur
	if cur == nil || b.ps.context() != bookContext(cur.id) {
		b.mu.Unlock()
		return
	}
	filePos := b.ps.q.CurrentIndex()
	due := time.Since(cur.lastSave) >= bookSaveEvery || filePos != cur.lastFile
	if due {
		cur.lastSave = time.Now()
		cur.lastFile = filePos
	}
	b.mu.Unlock()
	if due {
		go b.save()
	}
}

// bookHooks connects a BookService to the PlayerService: it is the
// BookController and a PlayerObserver. (Separate so these methods aren't
// bound to the frontend.)
type bookHooks struct{ b *BookService }

func (h bookHooks) NextChapter() error                      { return h.b.nextChapter() }
func (h bookHooks) PrevChapter() error                      { return h.b.prevChapter() }
func (h bookHooks) SkipBy(offset float64) error             { return h.b.skipBy(offset) }
func (h bookHooks) ChapterRemaining() (float64, bool, bool) { return h.b.chapterRemaining() }
func (h bookHooks) Ended()                                  { h.b.ended() }
func (h bookHooks) Save()                                   { h.b.save() }
func (h bookHooks) Leave()                                  { h.b.leave() }
func (h bookHooks) PlayerStatus(np NowPlaying)              { h.b.playerStatus(np) }
func (h bookHooks) PlayerPosition(p Position)               { h.b.playerPosition(p) }
func (h bookHooks) QueueChanged(queue.Snapshot)             {}

// ---- internals ----

// probe reads a file's chapters with a silent libmpv, started on first use.
func (b *BookService) probe(path string) (float64, []library.ChapterMark, error) {
	b.proberMu.Lock()
	defer b.proberMu.Unlock()
	if b.prober == nil {
		p, err := player.NewProber()
		if err != nil {
			return 0, nil, err
		}
		b.prober = p
	}
	info, err := b.prober.Probe(path)
	if err != nil {
		return 0, nil, err
	}
	marks := make([]library.ChapterMark, len(info.Chapters))
	for i, c := range info.Chapters {
		marks[i] = library.ChapterMark{Title: c.Title, Start: c.Start}
	}
	return info.Duration, marks, nil
}

// load makes book id the playing book, without touching the player.
func (b *BookService) load(id int64) error {
	d, err := b.lib.BookByID(id)
	if err != nil {
		return err
	}
	cur := &playingBook{
		id: id, files: d.FileList, durs: fileDurations(d.FileList), chapters: d.ChapterList,
		lastSave: time.Now(), lastFile: b.ps.q.CurrentIndex(), paused: true, jumped: -1,
		finished: d.Progress.Finished,
	}
	b.mu.Lock()
	b.cur = cur
	b.mu.Unlock()
	return nil
}

// playAt plays book d from pos seconds into file filePos, at its speed.
func (b *BookService) playAt(d library.BookDetail, filePos int, pos float64) error {
	if len(d.FileList) == 0 {
		return fmt.Errorf("%s has no audio files", d.Title)
	}
	if old := b.Current(); old != 0 && old != d.ID {
		b.save() // the book we're switching away from
	}
	tracks := make([]queue.Track, len(d.FileList))
	for i, f := range d.FileList {
		title := f.Title
		if title == "" {
			title = strings.TrimSuffix(filepath.Base(f.Path), filepath.Ext(f.Path))
		}
		tracks[i] = queue.Track{Path: f.Path, Title: title, Artist: d.Author, Album: d.Title, Duration: f.Duration}
	}
	speed := d.Progress.Speed
	if speed <= 0 {
		speed = 1
	}
	if d.Progress.Finished {
		if err := b.lib.SetBookFinished(d.ID, false); err != nil {
			return err
		}
	}
	filePos = max(0, min(filePos, len(tracks)-1))
	b.mu.Lock()
	b.cur = &playingBook{
		id: d.ID, files: d.FileList, durs: fileDurations(d.FileList), chapters: d.ChapterList,
		lastSave: time.Now(), lastFile: filePos, jumped: -1,
		pendFile: filePos, pendPos: pos, pendUntil: time.Now().Add(2 * time.Second),
	}
	b.mu.Unlock()
	if err := b.ps.playBook(bookContext(d.ID), tracks, filePos, pos, speed); err != nil {
		return err
	}
	if err := b.lib.SaveBookProgress(d.ID, filePos, pos, speed); err != nil {
		slog.Warn("saving the book position", "err", err)
	}
	emit(EventBooksChanged, nil)
	return nil
}

// where returns the playing book and the position in it.
func (b *BookService) where() (*playingBook, int, float64, bool) {
	b.mu.Lock()
	cur := b.cur
	if cur == nil || b.ps.context() != bookContext(cur.id) {
		b.mu.Unlock()
		return nil, 0, 0, false
	}
	if time.Now().Before(cur.pendUntil) {
		// still on the way to the file we just jumped to?
		f, p := cur.pendFile, cur.pendPos
		b.mu.Unlock()
		st := b.ps.p.Status()
		if st.Path != cur.files[f].Path || st.Idle {
			return cur, f, p, true
		}
		if pos := b.ps.p.Position(); pos < p-1 || pos > p+3 {
			return cur, f, p, true // the old file's position, not caught up yet
		}
		b.mu.Lock()
		cur.pendUntil = time.Time{}
		b.mu.Unlock()
	} else {
		b.mu.Unlock()
	}
	filePos := b.ps.q.CurrentIndex()
	if filePos < 0 || filePos >= len(cur.files) {
		return nil, 0, 0, false
	}
	return cur, filePos, b.ps.p.Position(), true
}

// seekTo goes to pos seconds into file filePos of the playing book, keeping
// it paused or playing as it was.
func (b *BookService) seekTo(filePos int, pos float64) error {
	b.mu.Lock()
	cur := b.cur
	if cur == nil || filePos < 0 || filePos >= len(cur.files) {
		b.mu.Unlock()
		return nil
	}
	path := cur.files[filePos].Path
	b.mu.Unlock()

	st := b.ps.p.Status()
	if filePos == b.ps.q.CurrentIndex() && !st.Idle && st.Path == path {
		b.mu.Lock()
		cur.pendUntil = time.Time{}
		b.mu.Unlock()
		return b.ps.p.Seek(pos)
	}
	b.mu.Lock()
	cur.pendFile, cur.pendPos, cur.pendUntil = filePos, pos, time.Now().Add(2*time.Second)
	b.mu.Unlock()
	if _, ok := b.ps.q.Jump(filePos); !ok {
		return nil
	}
	b.ps.queueChanged()
	if err := b.ps.p.Load(path, pos); err != nil {
		return err
	}
	if st.Idle { // it had stopped (e.g. at the end): play
		return b.ps.p.SetPaused(false)
	}
	return nil
}

func (b *BookService) runScan(scan func(context.Context, func(library.Progress)) error) {
	b.mu.Lock()
	b.scans++
	b.mu.Unlock()
	go func() {
		err := scan(b.ctx, b.onProgress)
		b.mu.Lock()
		b.scans--
		if b.scans == 0 {
			b.progress.Running = false
		}
		p := b.progress
		b.mu.Unlock()
		if err != nil && b.ctx.Err() == nil {
			slog.Warn("audiobook scan", "err", err)
			emit(EventError, "Audiobook scan failed: "+err.Error())
		}
		emit(EventBooksScan, p)
		emit(EventBooksChanged, nil)
	}()
}

func (b *BookService) onProgress(p library.Progress) {
	b.mu.Lock()
	p.Running = p.Running || b.scans > 0
	b.progress = p
	b.mu.Unlock()
	emit(EventBooksScan, p)
}

func fileDurations(files []library.BookFile) []float64 {
	d := make([]float64, len(files))
	for i, f := range files {
		d[i] = f.Duration
	}
	return d
}

func bookContext(id int64) string { return "book:" + strconv.FormatInt(id, 10) }

func bookID(ctx string) (int64, bool) {
	s, ok := strings.CutPrefix(ctx, "book:")
	if !ok {
		return 0, false
	}
	id, err := strconv.ParseInt(s, 10, 64)
	return id, err == nil
}

func init() {
	application.RegisterEvent[application.Void](EventBooksChanged)
	application.RegisterEvent[library.Progress](EventBooksScan)
	application.RegisterEvent[BookProgressEvent](EventBookProgress)
}
