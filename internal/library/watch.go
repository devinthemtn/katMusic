package library

import (
	"context"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// debounce is how long the watcher waits for changes to settle (e.g. a big
// copy) before re-indexing.
const debounce = 1500 * time.Millisecond

// Watcher re-indexes files as they change on disk. fsnotify isn't recursive,
// so every subfolder gets its own watch.
//
// Note: network and WSL /mnt/<drive> paths may not deliver change events;
// a manual rescan covers those.
type Watcher struct {
	lib      *Library
	fw       *fsnotify.Watcher
	onChange func()
	ctx      context.Context
	// index, if set, replaces the music indexing of a batch (book folders)
	index func(changed []string) error

	mu      sync.Mutex
	files   map[string]struct{} // changed or removed paths
	dirs    map[string]struct{} // new folders to scan
	timer   *time.Timer
	stopped bool
}

// Watch starts watching every library folder. onChange is called (from a
// background goroutine) after a batch of changes has been indexed.
func (l *Library) Watch(ctx context.Context, onChange func()) (*Watcher, error) {
	folders, err := l.Folders()
	if err != nil {
		return nil, err
	}
	return l.newWatcher(ctx, folders, onChange, nil)
}

// WatchBooks starts watching every audiobook folder; a change rescans the
// audiobook folder it is in (books whose files didn't change are skipped).
func (l *Library) WatchBooks(ctx context.Context, probe ChapterProber, onChange func()) (*Watcher, error) {
	folders, err := l.BookFolders()
	if err != nil {
		return nil, err
	}
	return l.newWatcher(ctx, folders, onChange, func(changed []string) error {
		roots, err := l.BookFolders()
		if err != nil {
			return err
		}
		for _, root := range roots {
			for _, c := range changed {
				if c == root || isUnder(c, root) {
					if err := l.ScanBookFolder(ctx, root, probe, nil); err != nil {
						return err
					}
					break
				}
			}
		}
		return nil
	})
}

func (l *Library) newWatcher(ctx context.Context, folders []string, onChange func(), index func([]string) error) (*Watcher, error) {
	fw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	w := &Watcher{lib: l, fw: fw, onChange: onChange, ctx: ctx, index: index,
		files: map[string]struct{}{}, dirs: map[string]struct{}{}}
	for _, f := range folders {
		w.AddFolder(f)
	}
	go w.loop()
	return w, nil
}

// AddFolder watches dir and all its subfolders.
func (w *Watcher) AddFolder(dir string) {
	filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		if path != dir && isHidden(d.Name()) {
			return filepath.SkipDir
		}
		if err := w.fw.Add(path); err != nil {
			// usually the inotify watch limit (fs.inotify.max_user_watches)
			slog.Warn("cannot watch folder", "path", path, "err", err)
			return filepath.SkipAll
		}
		return nil
	})
}

// RemoveFolder stops watching dir and its subfolders.
func (w *Watcher) RemoveFolder(dir string) {
	for _, p := range w.fw.WatchList() {
		if p == dir || isUnder(p, dir) {
			w.fw.Remove(p)
		}
	}
}

// Close stops the watcher.
func (w *Watcher) Close() error {
	w.mu.Lock()
	w.stopped = true
	if w.timer != nil {
		w.timer.Stop()
	}
	w.mu.Unlock()
	return w.fw.Close()
}

func (w *Watcher) loop() {
	for {
		select {
		case ev, ok := <-w.fw.Events:
			if !ok {
				return
			}
			w.handle(ev)
		case err, ok := <-w.fw.Errors:
			if !ok {
				return
			}
			slog.Warn("folder watcher", "err", err)
		}
	}
}

func (w *Watcher) handle(ev fsnotify.Event) {
	if isHidden(filepath.Base(ev.Name)) {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if ev.Has(fsnotify.Create) {
		if isDir, err := statDir(ev.Name); err == nil && isDir {
			// a new (or moved-in) folder: watch it and scan its contents
			go w.AddFolder(ev.Name)
			w.dirs[ev.Name] = struct{}{}
		} else {
			w.files[ev.Name] = struct{}{}
		}
	}
	if ev.Has(fsnotify.Write) || ev.Has(fsnotify.Remove) || ev.Has(fsnotify.Rename) {
		w.files[ev.Name] = struct{}{}
	}
	if w.stopped {
		return
	}
	if w.timer == nil {
		w.timer = time.AfterFunc(debounce, w.flush)
	} else {
		w.timer.Reset(debounce)
	}
}

func (w *Watcher) flush() {
	w.mu.Lock()
	files := make([]string, 0, len(w.files))
	for f := range w.files {
		files = append(files, f)
	}
	dirs := make([]string, 0, len(w.dirs))
	for d := range w.dirs {
		dirs = append(dirs, d)
	}
	w.files = map[string]struct{}{}
	w.dirs = map[string]struct{}{}
	w.mu.Unlock()

	if w.index != nil {
		if err := w.index(append(files, dirs...)); err != nil {
			slog.Warn("indexing changed books", "err", err)
		}
		if w.onChange != nil && (len(files) > 0 || len(dirs) > 0) {
			w.onChange()
		}
		return
	}
	if err := w.lib.UpdateFiles(w.ctx, files); err != nil {
		slog.Warn("indexing changed files", "err", err)
	}
	for _, d := range dirs {
		if err := w.lib.ScanFolder(w.ctx, d, nil); err != nil {
			slog.Warn("indexing new folder", "path", d, "err", err)
		}
	}
	if w.onChange != nil && (len(files) > 0 || len(dirs) > 0) {
		w.onChange()
	}
}

func statDir(path string) (bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	return info.IsDir(), nil
}
