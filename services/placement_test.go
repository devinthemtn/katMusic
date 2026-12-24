package services

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestPlaceRect(t *testing.T) {
	type rect = application.Rect
	first := rect{X: 0, Y: 0, Width: 1920, Height: 1040}
	right := rect{X: 1920, Y: 0, Width: 2560, Height: 1400}
	left := rect{X: -1920, Y: -200, Width: 1920, Height: 1040}
	small := rect{X: 0, Y: 0, Width: 800, Height: 400}
	centered := rect{X: 410, Y: 160, Width: 1100, Height: 720}
	win := func(x, y int) rect { return rect{X: x, Y: y, Width: 1100, Height: 720} }

	tests := []struct {
		name    string
		r       rect
		areas   []rect
		current rect
		want    rect
	}{
		{"on screen", win(100, 100), []rect{first}, first, win(100, 100)},
		{"second display", win(2500, 300), []rect{first, right}, first, win(2500, 300)},
		{"negative coordinates", win(-1800, -150), []rect{first, left}, first, win(-1800, -150)},
		{"second display removed", win(2500, 300), []rect{first}, first, centered},
		{"centers on the current display", win(9000, 300), []rect{first, right}, right, win(2650, 340)},
		{"top strip above the display", win(100, -300), []rect{first}, first, centered},
		{"only a sliver visible", win(1900, 100), []rect{first}, first, centered},
		{"partly off the side", win(1700, 100), []rect{first}, first, win(1700, 100)},
		{"spanning two displays", win(1500, 100), []rect{first, right}, first, win(1500, 100)},
		{"shrinks to fit, down to the minimum", win(5000, 0), []rect{small}, small, rect{X: 0, Y: 0, Width: 800, Height: MainMinHeight}},
		{"no displays known", win(9000, 9000), nil, rect{}, win(9000, 9000)},
		{"mini bar on screen", rect{X: 1700, Y: 0, Width: MiniWidth, Height: MiniHeight}, []rect{first}, first, rect{X: 1700, Y: 0, Width: MiniWidth, Height: MiniHeight}},
		{"mini bar off screen", rect{X: 0, Y: 1040, Width: MiniWidth, Height: MiniHeight}, []rect{first}, first, rect{X: 790, Y: 504, Width: MiniWidth, Height: MiniHeight}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, moved := placeRect(tt.r, tt.areas, tt.current, mainMinSize)
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
			if moved != (tt.want != tt.r) {
				t.Errorf("moved = %v", moved)
			}
		})
	}
}
