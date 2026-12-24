//go:build !windows

package services

import "github.com/wailsapp/wails/v3/pkg/application"

// cursorScreen returns nil: Wails can't tell where the mouse is here.
func cursorScreen(*application.App) *application.Screen { return nil }
