package services

import (
	"os"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"katmusic/internal/config"
)

// EventMode tells both windows which one is active: "full" or "mini".
const EventMode = "ui:mode"

// Mini bar size: short enough to sit on another window's title bar.
const (
	MiniWidth  = 340
	MiniHeight = 32
)

// UIService switches between the full window and the floating mini bar.
type UIService struct {
	cfg  *config.Store
	mu   sync.Mutex
	main *application.WebviewWindow
	mini *application.WebviewWindow
	mode string
}

// NewUIService creates the service; call AttachWindows once the windows exist.
func NewUIService(cfg *config.Store) *UIService {
	return &UIService{cfg: cfg, mode: "full"}
}

// AttachWindows gives the service its two windows. It is a function, not a
// method, so it isn't exposed to the frontend.
func AttachWindows(u *UIService, main, mini *application.WebviewWindow) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.main, u.mini = main, mini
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
	defer u.mu.Unlock()
	if u.mode == "mini" {
		return
	}
	u.saveMainLocked()
	c := u.cfg.Get()
	if c.MiniWindow.Valid() {
		u.mini.SetPosition(c.MiniWindow.X, c.MiniWindow.Y)
	} else {
		// first time: put it near where the main window's title bar was
		x, y := u.main.Position()
		w, _ := u.main.Size()
		u.mini.SetPosition(x+max(0, w-MiniWidth-160), y)
	}
	u.mini.SetAlwaysOnTop(c.MiniOnTop)
	u.main.Hide()
	u.mini.Show()
	u.mode = "mini"
	emit(EventMode, u.mode)
}

// ExitMini hides the mini bar and restores the main window.
func (u *UIService) ExitMini() {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.mode == "full" {
		return
	}
	u.saveMiniLocked()
	u.mini.Hide()
	u.main.Show()
	u.main.Focus()
	u.mode = "full"
	emit(EventMode, u.mode)
}

// ShowMain brings the full window to the front (leaving mini mode if needed).
func (u *UIService) ShowMain() {
	if u.Mode() == "mini" {
		u.ExitMini()
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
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
	defer u.mu.Unlock()
	u.mini.SetAlwaysOnTop(on)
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
	if u.mode == "mini" {
		u.saveMiniLocked()
	} else {
		u.saveMainLocked()
	}
}

func (u *UIService) saveMainLocked() {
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
