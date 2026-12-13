package services

import (
	"fmt"
	"hash/fnv"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"katmusic/internal/media"
	"katmusic/internal/meta"
	"katmusic/internal/queue"
)

// MediaBridge feeds player state to the OS media controls (MPRIS / media
// keys) and turns their requests into player actions. It isn't a Wails
// service, so nothing here is exposed to the frontend.
type MediaBridge struct {
	player   *PlayerService
	ui       *UIService
	artCache string

	mu      sync.Mutex
	ctl     media.Controls // nil until Start succeeds
	now     NowPlaying
	queue   queue.Snapshot
	lastPos float64
	lastAt  time.Time
	artFor  string // path whose art is in artPath
	artPath string
	// artLoading is the path whose art is being looked up in the background
	artLoading string
}

// NewMediaBridge creates the bridge and subscribes it to the player. Call
// before the app runs; call Start once it has started.
func NewMediaBridge(p *PlayerService, ui *UIService, cacheDir string) *MediaBridge {
	b := &MediaBridge{player: p, ui: ui, artCache: filepath.Join(cacheDir, "art")}
	go pruneArtCache(b.artCache, artCacheMaxAge)
	ObservePlayer(p, b)
	return b
}

// Start connects to the OS media controls. On failure (no session bus,
// media keys owned by another app) it logs and the bridge stays inactive.
func (b *MediaBridge) Start() {
	p, ui := b.player, b.ui
	warn := func(err error) {
		if err != nil {
			slog.Warn("media control", "err", err)
		}
	}
	ctl, err := media.Start(media.Handler{
		PlayPause:   func() { warn(p.TogglePause()) },
		Play:        func() { warn(p.Play()) },
		Pause:       func() { warn(p.Pause()) },
		Stop:        func() { warn(p.Stop()) },
		Next:        func() { warn(p.Next()) },
		Prev:        func() { warn(p.Prev()) },
		Seek:        func(o float64) { warn(p.SeekBy(o)) },
		SetPosition: func(pos float64) { warn(p.Seek(pos)) },
		SetVolume:   func(v float64) { warn(p.SetVolume(v * 100)) },
		SetShuffle:  p.SetShuffle,
		SetLoop: func(l media.Loop) {
			switch l {
			case media.LoopTrack:
				p.SetRepeat(string(queue.RepeatOne))
			case media.LoopPlaylist:
				p.SetRepeat(string(queue.RepeatAll))
			default:
				p.SetRepeat(string(queue.RepeatOff))
			}
		},
		Raise: ui.ShowMain,
		Quit:  ui.Quit,
	}, waitForWindow(ui))
	if err != nil {
		slog.Warn("OS media controls unavailable", "err", err)
		return
	}
	b.mu.Lock()
	b.ctl = ctl
	b.now = p.GetNowPlaying()
	b.queue = p.GetQueue()
	b.mu.Unlock()
	b.publish()
}

// Close disconnects from the OS.
func (b *MediaBridge) Close() {
	b.mu.Lock()
	ctl := b.ctl
	b.ctl = nil
	b.mu.Unlock()
	if ctl != nil {
		ctl.Close()
	}
}

// PlayerStatus implements PlayerObserver.
func (b *MediaBridge) PlayerStatus(np NowPlaying) {
	b.mu.Lock()
	b.now = np
	b.mu.Unlock()
	b.publish()
}

// QueueChanged implements PlayerObserver.
func (b *MediaBridge) QueueChanged(q queue.Snapshot) {
	b.mu.Lock()
	b.queue = q
	b.mu.Unlock()
	b.publish()
}

// PlayerPosition implements PlayerObserver. A position that doesn't follow
// from the last one plus elapsed time is reported as a seek.
func (b *MediaBridge) PlayerPosition(p Position) {
	b.mu.Lock()
	now := time.Now()
	expected := b.lastPos
	if !b.now.Paused && !b.now.Idle {
		expected += now.Sub(b.lastAt).Seconds()
	}
	seeked := !b.lastAt.IsZero() && math.Abs(p.Pos-expected) > 1.5
	b.lastPos, b.lastAt = p.Pos, now
	ctl := b.ctl
	b.mu.Unlock()
	if ctl != nil {
		ctl.Position(p.Pos, seeked)
	}
}

func (b *MediaBridge) publish() {
	b.mu.Lock()
	np, q, ctl := b.now, b.queue, b.ctl
	b.mu.Unlock()
	if ctl == nil {
		return
	}

	st := media.State{
		Status:  media.Playing,
		Volume:  np.Volume / 100,
		Shuffle: q.Shuffle,
		Loop:    media.LoopNone,
	}
	switch {
	case np.Idle:
		st.Status = media.Stopped
	case np.Paused:
		st.Status = media.Paused
	}
	switch q.Repeat {
	case queue.RepeatOne:
		st.Loop = media.LoopTrack
	case queue.RepeatAll:
		st.Loop = media.LoopPlaylist
	}
	if t := np.Track; t != nil && !np.Idle {
		st.Track = &media.Track{
			Path: t.Path, Title: t.Title, Artist: t.Artist, Album: t.Album,
			Duration: np.Duration, ArtPath: b.art(t.Path),
		}
	}
	n := len(q.Tracks)
	st.CanNext = n > 0 && (q.HasNext || q.Repeat != queue.RepeatOff)
	st.CanPrev = n > 0
	ctl.Update(st)
}

// art returns an image file for path's cover: a cover.jpg next to it, or the
// embedded picture written to the cache; "" if there is none. It never
// blocks: publish runs on the player's event goroutine, and reading tags from
// a slow or sleeping drive can take seconds. So the first call for a track
// returns "" and looks the art up in the background, then publishes again.
func (b *MediaBridge) art(path string) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.artFor == path {
		return b.artPath
	}
	if b.artLoading != path {
		b.artLoading = path
		go b.loadArt(path)
	}
	return ""
}

func (b *MediaBridge) loadArt(path string) {
	result := coverFile(filepath.Dir(path))
	if result == "" {
		result = b.cacheEmbeddedArt(path)
	}
	b.mu.Lock()
	current := b.artLoading == path
	if current {
		b.artFor, b.artPath, b.artLoading = path, result, ""
	}
	b.mu.Unlock()
	// a newer track may have started meanwhile; its own lookup publishes
	if current && result != "" {
		b.publish()
	}
}

func (b *MediaBridge) cacheEmbeddedArt(path string) string {
	t := meta.ReadWithArt(path)
	if t.Picture == nil || len(t.Picture.Data) == 0 {
		return ""
	}
	ext := strings.ToLower(t.Picture.Ext)
	if ext == "" {
		ext = "jpg"
	}
	// keyed by the picture, so an album's tracks share one file and a
	// changed cover gets a new one
	h := fnv.New64a()
	h.Write(t.Picture.Data)
	file := filepath.Join(b.artCache, fmt.Sprintf("%x.%s", h.Sum64(), strings.TrimPrefix(ext, ".")))
	if _, err := os.Stat(file); err == nil {
		now := time.Now()
		os.Chtimes(file, now, now) // still in use: keep it past pruneArtCache
		return file
	}
	if err := os.MkdirAll(b.artCache, 0o755); err != nil {
		return ""
	}
	if err := os.WriteFile(file, t.Picture.Data, 0o644); err != nil {
		return ""
	}
	return file
}

// artCacheMaxAge: cached covers not used for this long are deleted at startup.
const artCacheMaxAge = 60 * 24 * time.Hour

// pruneArtCache deletes cached covers older than maxAge (by modification
// time, which cacheEmbeddedArt refreshes on use).
func pruneArtCache(dir string, maxAge time.Duration) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-maxAge)
	for _, e := range entries {
		if info, err := e.Info(); err == nil && !e.IsDir() && info.ModTime().Before(cutoff) {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

// waitForWindow returns the main window's native handle on Windows, waiting
// briefly: the window is created after ApplicationStarted fires. 0 elsewhere.
func waitForWindow(ui *UIService) uintptr {
	if runtime.GOOS != "windows" {
		return 0
	}
	for range 50 {
		if h := windowHandle(ui); h != 0 {
			return h
		}
		time.Sleep(100 * time.Millisecond)
	}
	return 0
}
