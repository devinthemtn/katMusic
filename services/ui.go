package services

import (
	"os"
	"runtime"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"katmusic/internal/config"
)

// EventMode tells both windows which one is active: "full" or "mini".
const EventMode = "ui:mode"

// EventSettings sends Settings to both windows when one changes.
const EventSettings = "ui:settings"

// EventMorph fades one window's content in or out while the windows morph
// between full and mini.
const EventMorph = "ui:morph"

func init() {
	application.RegisterEvent[Settings](EventSettings)
	application.RegisterEvent[Morph](EventMorph)
}

// Morph asks the named window ("main" or "mini") to show or hide its content,
// with a short fade unless Instant.
type Morph struct {
	Window  string `json:"window"`
	Visible bool   `json:"visible"`
	Instant bool   `json:"instant"`
}

// Settings are the user preferences shown on the Settings page.
type Settings struct {
	Theme       string `json:"theme"` // "system", "light" or "dark"
	MiniOnTop   bool   `json:"miniOnTop"`
	StartInMini bool   `json:"startInMini"`
	AnimateMini bool   `json:"animateMini"`
	// CheckUpdates looks for a newer katMusic on GitHub once a day.
	CheckUpdates bool `json:"checkUpdates"`
}

// Mini bar size: short enough to sit on another window's title bar.
const (
	MiniWidth  = 340
	MiniHeight = 32
)

// Main window minimum size.
const (
	MainMinWidth  = 720
	MainMinHeight = 460
)

// Timing of the full <-> mini morph.
const (
	fadeTime  = 120 * time.Millisecond
	morphTime = 220 * time.Millisecond
)

// UIService switches between the full window and the floating mini bar.
type UIService struct {
	// Version is the app's version, set from the build; MpvVersion reports
	// libmpv's. Both are shown in About.
	Version    string
	MpvVersion func() string

	cfg  *config.Store
	mu   sync.Mutex
	main *application.WebviewWindow
	mini *application.WebviewWindow
	mode string
	// switching is set while a morph animation runs; mode changes are
	// ignored until it ends.
	switching bool
	// startMain is the main window's saved bounds until PlaceMain applies
	// them (Linux only); nil after that.
	startMain *application.Rect

	// update is the last update check's result; releasesURL is where it
	// looks (a test server in tests).
	update      UpdateInfo
	releasesURL string
}

// About is what the About box shows.
type About struct {
	Version    string `json:"version"`
	MpvVersion string `json:"mpvVersion"`
	Platform   string `json:"platform"` // e.g. "linux/amd64"
	Repo       string `json:"repo"`
}

// RepoURL is the project's home page.
const RepoURL = "https://github.com/devinthemtn/katMusic"

// About returns the version and project link.
func (u *UIService) About() About {
	a := About{Version: u.Version, Platform: runtime.GOOS + "/" + runtime.GOARCH, Repo: RepoURL}
	if a.Version == "" {
		a.Version = "dev"
	}
	if u.MpvVersion != nil {
		a.MpvVersion = u.MpvVersion()
	}
	return a
}

// NewUIService creates the service; call AttachWindows once the windows exist.
func NewUIService(cfg *config.Store) *UIService {
	u := &UIService{cfg: cfg, mode: "full"}
	if r := cfg.Get().MainWindow; r.Valid() && runtime.GOOS == "linux" && !nativeWayland() {
		u.startMain = &application.Rect{X: r.X, Y: r.Y, Width: r.W, Height: r.H}
	}
	return u
}

// AttachWindows gives the service its two windows. It is a function, not a
// method, so it isn't exposed to the frontend.
func AttachWindows(u *UIService, main, mini *application.WebviewWindow) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.main, u.mini = main, mini
}

// windowHandle returns the main window's HWND on Windows (where the OS media
// controls attach to a window), and 0 elsewhere.
func windowHandle(u *UIService) uintptr {
	if runtime.GOOS != "windows" {
		return 0
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.main == nil {
		return 0
	}
	return uintptr(u.main.NativeWindow())
}

// Mode returns "full" or "mini".
func (u *UIService) Mode() string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.mode
}

// EnterMini hides the main window and shows the mini bar.
func (u *UIService) EnterMini() {
	u.mu.Lock()
	if u.mode == "mini" || u.switching {
		u.mu.Unlock()
		return
	}
	placed := u.placeMainLocked()
	if placed == nil {
		u.saveMainLocked()
	}
	at := u.placeMiniLocked()
	if !u.canMorphLocked() {
		u.showMiniLocked(at)
		u.main.Hide()
		u.setModeLocked("mini")
		u.mu.Unlock()
		return
	}
	u.switching = true
	from, to := u.main.Bounds(), u.mini.Bounds()
	if placed != nil {
		from = *placed
	}
	to.X, to.Y = at.X, at.Y // a bar that was never shown has no bounds on Linux
	if to.Width <= 0 || to.Height <= 0 {
		to.Width, to.Height = at.Width, at.Height
	}
	u.mu.Unlock()

	// fade the content out, shrink the main window onto the mini bar's spot,
	// then swap windows and fade the bar's content in
	morph("mini", false, true)
	morph("main", false, false)
	time.Sleep(fadeTime)
	u.main.SetMinSize(1, 1)
	animateBounds(u.main, from, to, morphTime)

	u.mu.Lock()
	u.showMiniLocked(at)
	u.main.Hide()
	u.main.SetBounds(from)
	u.main.SetMinSize(MainMinWidth, MainMinHeight)
	u.switching = false
	u.setModeLocked("mini")
	u.mu.Unlock()
	morph("main", true, true)
	morph("mini", true, false)
}

// ExitMini hides the mini bar and restores the main window.
func (u *UIService) ExitMini() {
	u.mu.Lock()
	if u.mode == "full" || u.switching {
		u.mu.Unlock()
		return
	}
	u.saveMiniLocked()
	// X11 doesn't keep a hidden window's bounds, so use the saved ones there
	var restore *application.Rect
	if r := u.cfg.Get().MainWindow; runtime.GOOS == "linux" && !nativeWayland() && r.Valid() &&
		!u.main.IsMaximised() && !u.main.IsMinimised() && !u.main.IsFullscreen() {
		at, _ := placeOnScreen(u.main, application.Rect{X: r.X, Y: r.Y, Width: r.W, Height: r.H}, mainMinSize)
		restore = &at
	}
	if !u.canMorphLocked() {
		u.mini.Hide()
		u.main.Show()
		if restore != nil {
			u.settleLocked(u.main, "full", *restore)
		}
		u.main.Focus()
		u.setModeLocked("full")
		u.mu.Unlock()
		return
	}
	u.switching = true
	from, to := u.mini.Bounds(), u.main.Bounds()
	if r := u.cfg.Get().MainWindow; to.Width <= 0 && r.Valid() {
		to = application.Rect{X: r.X, Y: r.Y, Width: r.W, Height: r.H}
	}
	if restore != nil {
		to = *restore
	}
	u.mu.Unlock()

	// fade the bar out, put the (blank) main window over it and grow it back
	morph("main", false, true)
	morph("mini", false, false)
	time.Sleep(fadeTime)
	u.main.SetMinSize(1, 1)
	u.main.SetBounds(from)
	u.main.Show()
	u.mini.Hide()
	animateBounds(u.main, from, to, morphTime)
	u.main.SetMinSize(MainMinWidth, MainMinHeight)

	u.mu.Lock()
	u.main.Focus()
	u.switching = false
	u.setModeLocked("full")
	if restore != nil {
		u.settleLocked(u.main, "full", *restore)
	}
	u.mu.Unlock()
	morph("main", true, false)
	morph("mini", true, true)
}

// placeMiniLocked moves the (hidden) mini bar to where it should appear, or to
// the middle of the current display if that is off-screen, and returns its
// bounds there.
func (u *UIService) placeMiniLocked() application.Rect {
	c := u.cfg.Get()
	at := application.Rect{Width: MiniWidth, Height: MiniHeight}
	if c.MiniWindow.Valid() {
		at.X, at.Y = c.MiniWindow.X, c.MiniWindow.Y
	} else {
		// first time: put it near where the main window's title bar was
		x, y := u.main.Position()
		w, _ := u.main.Size()
		at.X, at.Y = x+max(0, w-MiniWidth-160), y
	}
	at, _ = placeOnScreen(u.mini, at, at.Size())
	u.mini.SetPosition(at.X, at.Y)
	u.mini.SetAlwaysOnTop(c.MiniOnTop)
	return at
}

// showMiniLocked shows the mini bar at the place placeMiniLocked chose.
func (u *UIService) showMiniLocked(at application.Rect) {
	u.mini.Show()
	if runtime.GOOS != "linux" || nativeWayland() {
		return
	}
	u.settleLocked(u.mini, "mini", at)
}

// settleLocked puts a window that was just shown on X11 where it belongs.
// GTK can't move a window that was never shown, and the window manager may
// pick its own place or size for it a moment after Show. So watch it briefly,
// and stop once a correction has held (after that, moves are the user's).
func (u *UIService) settleLocked(w *application.WebviewWindow, mode string, at application.Rect) {
	const (
		step  = 50 * time.Millisecond
		watch = 2 * time.Second
		held  = 300 * time.Millisecond
	)
	w.SetPosition(at.X, at.Y)
	go func() {
		start := time.Now()
		var corrected time.Time
		for time.Since(start) < watch {
			time.Sleep(step)
			u.mu.Lock()
			if u.mode != mode || u.switching || w.IsMaximised() || w.IsMinimised() || w.IsFullscreen() {
				u.mu.Unlock()
				return
			}
			b := w.Bounds()
			if b.Size() != at.Size() {
				w.SetSize(at.Width, at.Height)
			}
			if b.X != at.X || b.Y != at.Y {
				w.SetPosition(at.X, at.Y)
			}
			u.mu.Unlock()
			if b != at {
				corrected = time.Now()
			} else if !corrected.IsZero() && time.Since(corrected) > held {
				return
			}
		}
	}()
}

func (u *UIService) setModeLocked(mode string) {
	u.mode = mode
	emit(EventMode, mode)
}

// canMorphLocked reports whether to animate the switch: the setting is on,
// the main window is a normal visible-or-restorable window, and windows can
// be positioned (not on native Wayland).
func (u *UIService) canMorphLocked() bool {
	if !u.cfg.Get().AnimateMini || nativeWayland() {
		return false
	}
	if u.main.IsMaximised() || u.main.IsMinimised() || u.main.IsFullscreen() {
		return false
	}
	// entering mini from a hidden main window (e.g. at startup) has nothing to animate
	return u.mode == "mini" || u.main.IsVisible()
}

func nativeWayland() bool {
	return runtime.GOOS == "linux" && os.Getenv("WAYLAND_DISPLAY") != "" && os.Getenv("GDK_BACKEND") != "x11"
}

func morph(window string, visible, instant bool) {
	emit(EventMorph, Morph{Window: window, Visible: visible, Instant: instant})
}

// animateBounds moves and resizes w from one rect to another, easing in and out.
func animateBounds(w *application.WebviewWindow, from, to application.Rect, d time.Duration) {
	const frame = 16 * time.Millisecond
	lerp := func(a, b int, t float64) int { return a + int(float64(b-a)*t+0.5) }
	start := time.Now()
	tick := time.NewTicker(frame)
	defer tick.Stop()
	for range tick.C {
		p := float64(time.Since(start)) / float64(d)
		if p >= 1 {
			break
		}
		t := easeInOutCubic(p)
		w.SetBounds(application.Rect{
			X:      lerp(from.X, to.X, t),
			Y:      lerp(from.Y, to.Y, t),
			Width:  lerp(from.Width, to.Width, t),
			Height: lerp(from.Height, to.Height, t),
		})
	}
	w.SetBounds(to)
}

func easeInOutCubic(p float64) float64 {
	if p < 0.5 {
		return 4 * p * p * p
	}
	q := -2*p + 2
	return 1 - q*q*q/2
}

// ShowMain brings the full window to the front (leaving mini mode if needed).
func (u *UIService) ShowMain() {
	if u.Mode() == "mini" {
		u.ExitMini()
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.switching {
		return
	}
	if u.main.IsMinimised() {
		u.main.UnMinimise()
	}
	u.main.Show()
	u.main.Focus()
}

// ToggleMini switches mode.
func (u *UIService) ToggleMini() {
	if u.Mode() == "mini" {
		u.ExitMini()
	} else {
		u.EnterMini()
	}
}

// SetMiniOnTop pins or unpins the mini bar above other windows.
func (u *UIService) SetMiniOnTop(on bool) {
	u.cfg.Update(func(c *config.Config) { c.MiniOnTop = on })
	u.mu.Lock()
	u.mini.SetAlwaysOnTop(on)
	u.mu.Unlock()
	u.settingsChanged()
}

// MiniOnTop reports whether the mini bar is pinned.
func (u *UIService) MiniOnTop() bool { return u.cfg.Get().MiniOnTop }

// Minimise minimises the main window.
func (u *UIService) Minimise() { u.main.Minimise() }

// ToggleMaximise maximises or restores the main window.
func (u *UIService) ToggleMaximise() { u.main.ToggleMaximise() }

// Quit saves window positions and exits.
func (u *UIService) Quit() {
	u.SaveGeometry()
	application.Get().Quit()
}

// SaveGeometry records the visible window's position and size.
func (u *UIService) SaveGeometry() {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.switching {
		return // mid-animation bounds aren't worth saving
	}
	if u.mode == "mini" {
		u.saveMiniLocked()
	} else {
		u.saveMainLocked()
	}
}

func (u *UIService) saveMainLocked() {
	if u.startMain != nil {
		return // not at its saved position yet
	}
	if u.main.IsMaximised() || u.main.IsMinimised() {
		return
	}
	x, y := u.main.Position()
	w, h := u.main.Size()
	u.cfg.Update(func(c *config.Config) { c.MainWindow = config.Rect{X: x, Y: y, W: w, H: h} })
}

func (u *UIService) saveMiniLocked() {
	x, y := u.mini.Position()
	u.cfg.Update(func(c *config.Config) { c.MiniWindow = config.Rect{X: x, Y: y, W: MiniWidth, H: MiniHeight} })
}

// ShowInFolder opens the system file manager at path's folder, with the file
// selected where the file manager supports it.
func (u *UIService) ShowInFolder(path string) error {
	if _, err := os.Stat(path); err != nil {
		return err
	}
	return revealFile(path)
}

// GetSettings returns the current preferences.
func (u *UIService) GetSettings() Settings {
	c := u.cfg.Get()
	return Settings{Theme: NormalizeTheme(c.Theme), MiniOnTop: c.MiniOnTop, StartInMini: c.StartInMini, AnimateMini: c.AnimateMini, CheckUpdates: c.CheckUpdates}
}

// SetTheme switches between "system", "light" and "dark".
func (u *UIService) SetTheme(theme string) {
	theme = NormalizeTheme(theme)
	u.cfg.Update(func(c *config.Config) { c.Theme = theme })
	bg := WindowBackground(theme)
	u.mu.Lock()
	for _, w := range []*application.WebviewWindow{u.main, u.mini} {
		if w != nil {
			w.SetBackgroundColour(bg)
		}
	}
	u.mu.Unlock()
	u.settingsChanged()
}

// SetStartInMini chooses whether katMusic opens as the mini bar.
func (u *UIService) SetStartInMini(on bool) {
	u.cfg.Update(func(c *config.Config) { c.StartInMini = on })
	u.settingsChanged()
}

// SetAnimateMini turns the full <-> mini morph animation on or off.
func (u *UIService) SetAnimateMini(on bool) {
	u.cfg.Update(func(c *config.Config) { c.AnimateMini = on })
	u.settingsChanged()
}

func (u *UIService) settingsChanged() {
	if app := application.Get(); app != nil {
		app.Event.Emit(EventSettings, u.GetSettings())
	}
}

// NormalizeTheme maps unknown values to the default, "dark".
func NormalizeTheme(theme string) string {
	switch theme {
	case "system", "light", "dark":
		return theme
	}
	return "dark"
}

// WindowBackground is the native window colour for a theme, shown before
// and behind the page, so a light theme doesn't flash dark.
func WindowBackground(theme string) application.RGBA {
	light := theme == "light"
	if theme == "system" {
		if app := application.Get(); app != nil && app.Env != nil {
			light = !app.Env.IsDarkMode()
		}
	}
	if light {
		return application.NewRGB(246, 246, 249)
	}
	return application.NewRGB(18, 18, 24)
}
