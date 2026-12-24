package services

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

// cursorScreen returns the display the mouse is on, or nil if unknown.
func cursorScreen(app *application.App) *application.Screen {
	x, y, ok := w32.GetCursorPos()
	if !ok {
		return nil
	}
	return app.Screen.ScreenNearestPhysicalPoint(application.Point{X: x, Y: y})
}
