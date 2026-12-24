package services

import (
	"runtime"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"katmusic/internal/config"
)

// A window counts as on-screen when at least this much of its top strip (what
// you drag it by; the windows have no frame) is on one display.
const (
	gripHeight    = 32
	minGripWidth  = 100
	minGripHeight = 16
)

// reachable reports whether a window at r can be seen and dragged on one of
// the displays' work areas.
func reachable(r application.Rect, areas []application.Rect) bool {
	grip := application.Rect{X: r.X, Y: r.Y, Width: r.Width, Height: min(r.Height, gripHeight)}
	for _, a := range areas {
		seen := grip.Intersect(a)
		if !seen.IsEmpty() && seen.Width >= min(minGripWidth, r.Width) && seen.Height >= min(minGripHeight, r.Height) {
			return true
		}
	}
	return false
}

// centerIn centers r in area, shrinking it to fit but not below minSize. If it
// still doesn't fit, its top left corner stays inside.
func centerIn(r, area application.Rect, minSize application.Size) application.Rect {
	w := max(min(r.Width, area.Width), min(r.Width, minSize.Width))
	h := max(min(r.Height, area.Height), min(r.Height, minSize.Height))
	return application.Rect{
		X:      area.X + max(0, (area.Width-w)/2),
		Y:      area.Y + max(0, (area.Height-h)/2),
		Width:  w,
		Height: h,
	}
}

// placeRect returns r if it is reachable, or else r centered in current, and
// whether it had to move. With no known displays r is left alone.
func placeRect(r application.Rect, areas []application.Rect, current application.Rect, minSize application.Size) (application.Rect, bool) {
	if len(areas) == 0 || current.IsEmpty() || reachable(r, areas) {
		return r, false
	}
	return centerIn(r, current, minSize), true
}

// workArea is s's work area in the units window positions use: Wails moves
// windows in DIPs on Windows, but in raw pixels on X11.
func workArea(s *application.Screen) application.Rect {
	if runtime.GOOS == "linux" {
		return s.PhysicalWorkArea
	}
	return s.WorkArea
}

// currentScreen is the display with the mouse if that's known, or else the one
// w is on, or else the primary one. It may be nil.
func currentScreen(app *application.App, w *application.WebviewWindow) *application.Screen {
	if s := cursorScreen(app); s != nil {
		return s
	}
	if s, err := w.GetScreen(); err == nil && s != nil {
		return s
	}
	return app.Screen.GetPrimary()
}

// placeOnScreen checks w's saved bounds against the connected displays. If
// they are off-screen it returns bounds centered on the current display, and
// that display; otherwise the bounds as they were, and nil.
func placeOnScreen(w *application.WebviewWindow, r application.Rect, minSize application.Size) (application.Rect, *application.Screen) {
	app := application.Get()
	if app == nil {
		return r, nil
	}
	var areas []application.Rect
	for _, s := range app.Screen.GetAll() {
		areas = append(areas, workArea(s))
	}
	cur := currentScreen(app, w)
	if cur == nil {
		return r, nil
	}
	// sizes are always in DIPs, so on X11 convert them to match positions
	scale := 1.0
	if runtime.GOOS == "linux" && cur.ScaleFactor > 0 {
		scale = float64(cur.ScaleFactor)
	}
	px := func(n int) int { return int(float64(n) * scale) }
	scaled := application.Rect{X: r.X, Y: r.Y, Width: px(r.Width), Height: px(r.Height)}
	to, moved := placeRect(scaled, areas, workArea(cur), application.Size{Width: px(minSize.Width), Height: px(minSize.Height)})
	if !moved {
		return r, nil
	}
	if to.Width == scaled.Width {
		to.Width = r.Width
	} else {
		to.Width = int(float64(to.Width) / scale)
	}
	if to.Height == scaled.Height {
		to.Height = r.Height
	} else {
		to.Height = int(float64(to.Height) / scale)
	}
	return to, cur
}

var mainMinSize = application.Size{Width: MainMinWidth, Height: MainMinHeight}

// placeMainBeforeShow fixes an off-screen saved position before the main
// window is created. Only Windows knows its displays that early; on Linux
// PlaceMain does it once the window is up.
func (u *UIService) placeMainBeforeShow() {
	if runtime.GOOS == "linux" {
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	r := u.cfg.Get().MainWindow
	if u.main == nil || !r.Valid() {
		return
	}
	from := application.Rect{X: r.X, Y: r.Y, Width: r.W, Height: r.H}
	to, screen := placeOnScreen(u.main, from, mainMinSize)
	if screen == nil {
		return
	}
	if to.Size() != from.Size() {
		u.main.SetSize(to.Width, to.Height)
	}
	u.main.SetScreen(screen)
	u.main.Center()
}

// PlaceMain puts the main window at its saved position on Linux, or centers it
// if that is off-screen. Call it once the window's page has loaded. Wails can't
// restore the position itself there: it takes the initial X/Y as relative to
// the monitor, and the saved ones are absolute. It is a function, not a method,
// so it isn't exposed to the frontend.
func PlaceMain(u *UIService) {
	u.mu.Lock()
	defer u.mu.Unlock()
	for u.switching {
		u.mu.Unlock()
		time.Sleep(50 * time.Millisecond)
		u.mu.Lock()
	}
	u.placeMainLocked()
	u.startMain = nil // even if it failed: from here on the user's moves count
}

// placeMainLocked does PlaceMain's work, once, and returns where it put the
// window. It returns nil if that was done before, or if the window or the
// displays aren't ready.
//
// X11 moves windows a little later, so use the result rather than asking the
// window for its position.
func (u *UIService) placeMainLocked() *application.Rect {
	if u.startMain == nil || u.main.Bounds().Width <= 0 || len(application.Get().Screen.GetAll()) == 0 {
		return nil
	}
	to, _ := placeOnScreen(u.main, *u.startMain, mainMinSize)
	u.startMain = nil
	u.main.SetBounds(to)
	u.cfg.Update(func(c *config.Config) {
		c.MainWindow = config.Rect{X: to.X, Y: to.Y, W: to.Width, H: to.Height}
	})
	return &to
}

// StartInMini opens the mini bar when the app starts. On Linux the window and
// the displays may not be ready yet, so it waits for them first.
func StartInMini(u *UIService) {
	if runtime.GOOS == "linux" {
		for range 60 {
			if u.main.IsVisible() && u.main.Bounds().Width > 0 && len(application.Get().Screen.GetAll()) > 0 {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	u.EnterMini()
}
