//go:build windows

package media

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procCreateWindowExW  = user32.NewProc("CreateWindowExW")
	procDestroyWindow    = user32.NewProc("DestroyWindow")
	procPeekMessageW     = user32.NewProc("PeekMessageW")
	procDispatchMessageW = user32.NewProc("DispatchMessageW")
)

// testWindow creates a plain top-level window on its own thread and pumps
// its messages until stop is closed.
func testWindow(t *testing.T) (hwnd uintptr, stop func()) {
	t.Helper()
	ready := make(chan uintptr)
	quit := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		cls, _ := windows.UTF16PtrFromString("STATIC")
		title, _ := windows.UTF16PtrFromString("katMusic SMTC test")
		const wsOverlappedWindow = 0x00CF0000
		h, _, _ := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(title)),
			wsOverlappedWindow, 0, 0, 200, 100, 0, 0, 0, 0)
		ready <- h
		var m msg
		for {
			select {
			case <-quit:
				procDestroyWindow.Call(h)
				return
			default:
			}
			const pmRemove = 1
			for {
				r, _, _ := procPeekMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, pmRemove)
				if r == 0 {
					break
				}
				procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	hwnd = <-ready
	if hwnd == 0 {
		t.Fatal("CreateWindowEx failed")
	}
	return hwnd, func() { close(quit) }
}

// powershell runs a Windows PowerShell 5.1 script (it can use WinRT types).
func powershell(t *testing.T, script string) string {
	t.Helper()
	f := filepath.Join(t.TempDir(), "q.ps1")
	if err := os.WriteFile(f, []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", f).CombinedOutput()
	if err != nil {
		t.Fatalf("powershell: %v\n%s", err, out)
	}
	return strings.ReplaceAll(string(out), "\r", "")
}

const psSessions = `
$null = [Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager,Windows.Media.Control,ContentType=WindowsRuntime]
Add-Type -AssemblyName System.Runtime.WindowsRuntime
$asTask = ([System.WindowsRuntimeSystemExtensions].GetMethods() | ? { $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation` + "`" + `1' })[0]
function Await($op, [type]$t) { $task = $asTask.MakeGenericMethod($t).Invoke($null, @($op)); $null = $task.Wait(-1); $task.Result }
$mgr = Await ([Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager]::RequestAsync()) ([Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager])
$me = $mgr.GetSessions() | ? { $_.SourceAppUserModelId -like '*media.test*' } | Select-Object -First 1
if (-not $me) { "NOSESSION"; $mgr.GetSessions() | % { "other: " + $_.SourceAppUserModelId }; exit }
$p = Await ($me.TryGetMediaPropertiesAsync()) ([Windows.Media.Control.GlobalSystemMediaTransportControlsSessionMediaProperties])
"title=" + $p.Title
"artist=" + $p.Artist
"album=" + $p.AlbumTitle
"thumb=" + ($p.Thumbnail -ne $null)
$i = $me.GetPlaybackInfo()
"status=" + $i.PlaybackStatus
"next=" + $i.Controls.IsNextEnabled
"shuffle=" + $i.IsShuffleActive
"end=" + $me.GetTimelineProperties().EndTime.TotalSeconds
ACTION
`

// TestSMTCWithWindows registers with the real Windows media controls and
// reads them back through the session manager the overlay uses. It changes
// what the Windows media overlay shows, so it only runs when asked:
// KATMUSIC_SMTC_TEST=1.
func TestSMTCWithWindows(t *testing.T) {
	if os.Getenv("KATMUSIC_SMTC_TEST") == "" {
		t.Skip("set KATMUSIC_SMTC_TEST=1 to test against the Windows media controls")
	}
	hwnd, stop := testWindow(t)
	defer stop()

	pressed := make(chan string, 8)
	h := Handler{
		Play:  func() { pressed <- "play" },
		Pause: func() { pressed <- "pause" },
		Next:  func() { pressed <- "next" },
		Prev:  func() { pressed <- "prev" },
		Stop:  func() { pressed <- "stop" },
	}
	c, err := startSMTC(h, hwnd)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	art := filepath.Join(t.TempDir(), "cover.bmp")
	os.WriteFile(art, tinyBMP(), 0o644)
	c.Update(State{
		Status:  Playing,
		Track:   &Track{Path: `C:\music\song.mp3`, Title: "SMTC test song", Artist: "Test Artist", Album: "Test Album", Duration: 200, ArtPath: art},
		CanNext: true, CanPrev: true, Shuffle: true, Loop: LoopPlaylist,
	})
	time.Sleep(time.Second)

	out := powershell(t, strings.Replace(psSessions, "ACTION", `$null = Await ($me.TryPauseAsync()) ([bool]); $null = Await ($me.TrySkipNextAsync()) ([bool]); "pressed"`, 1))
	t.Logf("Windows sees:\n%s", out)
	if strings.Contains(out, "NOSESSION") {
		t.Fatal("no media session for this process")
	}
	for _, want := range []string{"title=SMTC test song", "artist=Test Artist", "album=Test Album", "status=Playing", "next=True", "shuffle=True", "end=200", "thumb=True"} {
		if !strings.Contains(out, want+"\n") {
			t.Errorf("missing %q", want)
		}
	}

	var got []string
	timeout := time.After(3 * time.Second)
	for len(got) < 2 {
		select {
		case b := <-pressed:
			got = append(got, b)
		case <-timeout:
			t.Fatalf("buttons received %v, want [pause next]", got)
		}
	}
	if strings.Join(got, ",") != "pause,next" {
		t.Errorf("buttons %v, want [pause next]", got)
	}

	// paused and cleared states reach Windows too
	c.Update(State{Status: Paused, Track: &Track{Title: "SMTC test song", Artist: "Test Artist", Duration: 200}})
	time.Sleep(500 * time.Millisecond)
	if out := powershell(t, strings.Replace(psSessions, "ACTION", "", 1)); !strings.Contains(out, "status=Paused\n") {
		t.Errorf("after pause, Windows sees:\n%s", out)
	}
}

// tinyBMP is a 2×2 red bitmap.
func tinyBMP() []byte {
	b := []byte{'B', 'M', 70, 0, 0, 0, 0, 0, 0, 0, 54, 0, 0, 0,
		40, 0, 0, 0, 2, 0, 0, 0, 2, 0, 0, 0, 1, 0, 24, 0, 0, 0, 0, 0, 16, 0, 0, 0, 0x13, 0x0b, 0, 0, 0x13, 0x0b, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	row := []byte{0, 0, 255, 0, 0, 255, 0, 0}
	return append(append(b, row...), row...)
}
