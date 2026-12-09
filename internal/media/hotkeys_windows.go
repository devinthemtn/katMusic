//go:build windows

package media

import (
	"errors"
	"log/slog"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows fallback: the keyboard's media keys, registered as global hot keys,
// for when SystemMediaTransportControls (smtc_windows.go) can't be used.

var (
	user32               = windows.NewLazySystemDLL("user32.dll")
	procRegisterHotKey   = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey = user32.NewProc("UnregisterHotKey")
	procGetMessageW      = user32.NewProc("GetMessageW")
	procPostThreadMsgW   = user32.NewProc("PostThreadMessageW")
)

const (
	wmHotkey    = 0x0312
	wmQuit      = 0x0012
	modNoRepeat = 0x4000

	vkMediaNext      = 0xB0
	vkMediaPrev      = 0xB1
	vkMediaStop      = 0xB2
	vkMediaPlayPause = 0xB3
)

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	ptX     int32
	ptY     int32
	private uint32
}

type hotkeys struct {
	h        Handler
	threadID uint32
	done     chan struct{}
}

// Start connects to the Windows media controls (the media overlay, Quick
// Settings and media keys) for the top-level window hwnd. If that fails it
// registers the media keys as global hot keys instead.
func Start(h Handler, hwnd uintptr) (Controls, error) {
	c, err := startSMTC(h, hwnd)
	if err == nil {
		return c, nil
	}
	slog.Warn("Windows media controls unavailable; using media-key hot keys", "err", err)
	return startHotkeys(h)
}

// startHotkeys registers the media keys. It fails only if none could be
// registered (another app, such as a running media player, may own them).
func startHotkeys(h Handler) (Controls, error) {
	k := &hotkeys{h: h, done: make(chan struct{})}
	ready := make(chan error, 1)
	go k.run(ready)
	if err := <-ready; err != nil {
		return nil, err
	}
	return k, nil
}

func (k *hotkeys) run(ready chan<- error) {
	defer close(k.done)
	// Hot key messages go to the thread that registered them, so this
	// goroutine keeps its OS thread for its whole life.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	k.threadID = windows.GetCurrentThreadId()

	keys := map[uintptr]func(){
		vkMediaPlayPause: k.h.PlayPause,
		vkMediaNext:      k.h.Next,
		vkMediaPrev:      k.h.Prev,
		vkMediaStop:      k.h.Stop,
	}
	actions := map[uintptr]func(){}
	for vk, f := range keys {
		if f == nil {
			continue
		}
		id := vk // the virtual-key code doubles as the hot key id
		r, _, err := procRegisterHotKey.Call(0, id, modNoRepeat, vk)
		if r == 0 {
			slog.Warn("media key unavailable (used by another app?)", "vk", vk, "err", err)
			continue
		}
		actions[id] = f
	}
	if len(actions) == 0 {
		ready <- errors.New("no media keys could be registered")
		return
	}
	ready <- nil

	var m msg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 { // 0 = WM_QUIT, -1 = error
			break
		}
		if m.message == wmHotkey {
			if f := actions[m.wParam]; f != nil {
				go f()
			}
		}
	}
	for id := range actions {
		procUnregisterHotKey.Call(0, id)
	}
}

func (k *hotkeys) Update(State)           {}
func (k *hotkeys) Position(float64, bool) {}

func (k *hotkeys) Close() error {
	procPostThreadMsgW.Call(uintptr(k.threadID), wmQuit, 0, 0)
	<-k.done
	return nil
}
