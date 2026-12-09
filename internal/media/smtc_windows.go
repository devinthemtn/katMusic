//go:build windows

package media

// Windows: SystemMediaTransportControls (SMTC), the API behind the media
// overlay that appears on media keys, the Quick Settings media controls and
// the lock screen. The media keys reach katMusic through it too.
//
// This talks to WinRT directly through its COM ABI: no cgo, no generated
// bindings. Interface IDs and vtable slots are from the Windows metadata
// (checked against Windows.Media.winmd); slot 6 is the first method after
// IInspectable's six.

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	combase                    = windows.NewLazySystemDLL("combase.dll")
	procRoInitialize           = combase.NewProc("RoInitialize")
	procRoGetActivationFactory = combase.NewProc("RoGetActivationFactory")
	procRoActivateInstance     = combase.NewProc("RoActivateInstance")
	procWindowsCreateString    = combase.NewProc("WindowsCreateString")
	procWindowsDeleteString    = combase.NewProc("WindowsDeleteString")

	shlwapi                      = windows.NewLazySystemDLL("shlwapi.dll")
	procSHCreateMemStream        = shlwapi.NewProc("SHCreateMemStream")
	shcore                       = windows.NewLazySystemDLL("shcore.dll")
	procCreateRandomAccessOverSt = shcore.NewProc("CreateRandomAccessStreamOverStream")
)

var (
	iidUnknown            = windows.GUID{Data1: 0x00000000, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidAgileObject        = windows.GUID{Data1: 0x94ea2b94, Data2: 0xe9cc, Data3: 0x49e0, Data4: [8]byte{0xc0, 0xff, 0xee, 0x64, 0xca, 0x8f, 0x5b, 0x90}}
	iidSMTCInterop        = windows.GUID{Data1: 0xddb0472d, Data2: 0xc911, Data3: 0x4a1f, Data4: [8]byte{0x86, 0xd9, 0xdc, 0x3d, 0x71, 0xa9, 0x5f, 0x5a}}
	iidSMTC               = windows.GUID{Data1: 0x99fa3ff4, Data2: 0x1742, Data3: 0x42a6, Data4: [8]byte{0x90, 0x2e, 0x08, 0x7d, 0x41, 0xf9, 0x65, 0xec}}
	iidSMTC2              = windows.GUID{Data1: 0xea98d2f6, Data2: 0x7f3c, Data3: 0x4af2, Data4: [8]byte{0xa5, 0x86, 0x72, 0x88, 0x98, 0x08, 0xef, 0xb1}}
	iidButtonHandler      = windows.GUID{Data1: 0x0557e996, Data2: 0x7b23, Data3: 0x5bae, Data4: [8]byte{0xaa, 0x81, 0xea, 0x0d, 0x67, 0x11, 0x43, 0xa4}}
	iidMusicProps2        = windows.GUID{Data1: 0x00368462, Data2: 0x97d3, Data3: 0x44b9, Data4: [8]byte{0xb0, 0x0f, 0x00, 0x8a, 0xfc, 0xef, 0xaf, 0x18}}
	iidTimeline           = windows.GUID{Data1: 0x5125316a, Data2: 0xc3a2, Data3: 0x475b, Data4: [8]byte{0x85, 0x07, 0x93, 0x53, 0x4d, 0xc8, 0x8f, 0x15}}
	iidStreamRefStatics   = windows.GUID{Data1: 0x857309dc, Data2: 0x3fbf, Data3: 0x4e7d, Data4: [8]byte{0x98, 0x6f, 0xef, 0x3b, 0x1a, 0x07, 0xa9, 0x64}}
	iidRandomAccessStream = windows.GUID{Data1: 0x905a0fe1, Data2: 0xbc53, Data3: 0x11df, Data4: [8]byte{0x8c, 0x49, 0x00, 0x1e, 0x4f, 0xc6, 0x86, 0xda}}
)

// vtable slots
const (
	slotQueryInterface = 0
	slotRelease        = 2

	// ISystemMediaTransportControls
	smtcPutPlaybackStatus = 7
	smtcGetDisplayUpdater = 8
	smtcPutIsEnabled      = 11
	smtcPutIsPlayEnabled  = 13
	smtcPutIsStopEnabled  = 15
	smtcPutIsPauseEnabled = 17
	smtcPutIsPrevEnabled  = 25
	smtcPutIsNextEnabled  = 27
	smtcAddButtonPressed  = 32
	smtcRemButtonPressed  = 33
	// ISystemMediaTransportControls2
	smtc2PutAutoRepeatMode = 7
	smtc2PutShuffle        = 9
	smtc2UpdateTimeline    = 12
	// ISystemMediaTransportControlsDisplayUpdater
	duPutType          = 7
	duPutThumbnail     = 11
	duGetMusicProps    = 12
	duClearAll         = 16
	duUpdate           = 17
	musicPutTitle      = 7
	musicPutAlbumArtst = 9
	musicPutArtist     = 11
	music2PutAlbum     = 7
	// ISystemMediaTransportControlsTimelineProperties
	tlPutStart   = 7
	tlPutEnd     = 9
	tlPutMinSeek = 11
	tlPutMaxSeek = 13
	tlPutPos     = 15
	// IRandomAccessStreamReferenceStatics
	refCreateFromStream = 8
	// ISystemMediaTransportControlsButtonPressedEventArgs
	argsGetButton = 6
)

// enum values
const (
	statusStopped = 2
	statusPlaying = 3
	statusPaused  = 4

	typeMusic = 1

	repeatNone  = 0
	repeatTrack = 1
	repeatList  = 2

	buttonPlay     = 0
	buttonPause    = 1
	buttonStop     = 2
	buttonNext     = 6
	buttonPrevious = 7
)

const ptrSize = unsafe.Sizeof(uintptr(0))

// vcall calls method slot of the COM object obj.
func vcall(obj unsafe.Pointer, slot int, args ...uintptr) error {
	vtbl := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(vtbl, uintptr(slot)*ptrSize))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(obj)}, args...)...)
	if int32(r) < 0 {
		return fmt.Errorf("HRESULT 0x%08x", uint32(r))
	}
	return nil
}

func release(obj unsafe.Pointer) {
	if obj != nil {
		vcall(obj, slotRelease)
	}
}

func queryInterface(obj unsafe.Pointer, iid *windows.GUID) (unsafe.Pointer, error) {
	var out unsafe.Pointer
	err := vcall(obj, slotQueryInterface, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	return out, err
}

func hresult(r uintptr) error {
	if int32(r) < 0 {
		return fmt.Errorf("HRESULT 0x%08x", uint32(r))
	}
	return nil
}

// hstring is a WinRT string; free it with WindowsDeleteString.
type hstring uintptr

func newHString(s string) (hstring, error) {
	if s == "" {
		return 0, nil // the null HSTRING is the empty string
	}
	u, err := windows.UTF16FromString(s)
	if err != nil {
		return 0, err
	}
	var h hstring
	r, _, _ := procWindowsCreateString.Call(uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&h)))
	return h, hresult(r)
}

func (h hstring) free() {
	if h != 0 {
		procWindowsDeleteString.Call(uintptr(h))
	}
}

func activationFactory(class string, iid *windows.GUID) (unsafe.Pointer, error) {
	name, err := newHString(class)
	if err != nil {
		return nil, err
	}
	defer name.free()
	var f unsafe.Pointer
	r, _, _ := procRoGetActivationFactory.Call(uintptr(name), uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&f)))
	if err := hresult(r); err != nil {
		return nil, fmt.Errorf("activation factory %s: %w", class, err)
	}
	return f, nil
}

func activateInstance(class string) (unsafe.Pointer, error) {
	name, err := newHString(class)
	if err != nil {
		return nil, err
	}
	defer name.free()
	var obj unsafe.Pointer
	r, _, _ := procRoActivateInstance.Call(uintptr(name), uintptr(unsafe.Pointer(&obj)))
	if err := hresult(r); err != nil {
		return nil, fmt.Errorf("activate %s: %w", class, err)
	}
	return obj, nil
}

// putString calls a put_X(HSTRING) method.
func putString(obj unsafe.Pointer, slot int, s string) error {
	h, err := newHString(s)
	if err != nil {
		return err
	}
	defer h.free()
	return vcall(obj, slot, uintptr(h))
}

func putBool(obj unsafe.Pointer, slot int, b bool) error {
	var v uintptr
	if b {
		v = 1
	}
	return vcall(obj, slot, v)
}

// ---- the ButtonPressed delegate, a COM object implemented in Go ----

// buttonDelegate implements
// TypedEventHandler<SystemMediaTransportControls, ...ButtonPressedEventArgs>.
// Its memory is Go-owned and kept reachable through delegates until Close.
type buttonDelegate struct {
	vtbl  *delegateVtbl
	refs  int32
	onBtn func(button int32)
}

type delegateVtbl struct {
	queryInterface, addRef, release, invoke uintptr
}

var (
	delegateVtblOnce sync.Once
	sharedVtbl       *delegateVtbl
	delegatesMu      sync.Mutex
	delegates        = map[*buttonDelegate]struct{}{} // keeps them alive while Windows holds them
)

func newButtonDelegate(onBtn func(int32)) *buttonDelegate {
	delegateVtblOnce.Do(func() {
		sharedVtbl = &delegateVtbl{
			queryInterface: syscall.NewCallback(delegateQueryInterface),
			addRef:         syscall.NewCallback(delegateAddRef),
			release:        syscall.NewCallback(delegateRelease),
			invoke:         syscall.NewCallback(delegateInvoke),
		}
	})
	d := &buttonDelegate{vtbl: sharedVtbl, refs: 1, onBtn: onBtn}
	delegatesMu.Lock()
	delegates[d] = struct{}{}
	delegatesMu.Unlock()
	return d
}

func delegateQueryInterface(this *buttonDelegate, iid *windows.GUID, out *unsafe.Pointer) uintptr {
	switch *iid {
	case iidUnknown, iidAgileObject, iidButtonHandler:
		*out = unsafe.Pointer(this)
		delegateAddRef(this)
		return 0 // S_OK
	}
	*out = nil
	return 0x80004002 // E_NOINTERFACE
}

func delegateAddRef(this *buttonDelegate) uintptr {
	delegatesMu.Lock()
	defer delegatesMu.Unlock()
	this.refs++
	return uintptr(this.refs)
}

func delegateRelease(this *buttonDelegate) uintptr {
	delegatesMu.Lock()
	defer delegatesMu.Unlock()
	this.refs--
	if this.refs <= 0 {
		delete(delegates, this)
	}
	return uintptr(max(this.refs, 0))
}

// delegateInvoke receives (sender, args) as raw interface pointers.
func delegateInvoke(this *buttonDelegate, sender, args uintptr) uintptr {
	argsObj := *(*unsafe.Pointer)(unsafe.Pointer(&args)) // reinterpret, not convert
	var button int32
	if vcall(argsObj, argsGetButton, uintptr(unsafe.Pointer(&button))) == nil {
		go this.onBtn(button) // don't block Windows' thread
	}
	return 0
}

// ---- the controls ----

type smtc struct {
	h     Handler
	calls chan func() // run on the WinRT thread
	done  chan struct{}

	// owned by the WinRT thread
	ctl, ctl2, updater, music unsafe.Pointer
	delegate                  *buttonDelegate
	token                     int64
	last                      State
	lastTrack                 Track
	hadTrack                  bool
}

// startSMTC attaches media controls to the top-level window hwnd.
func startSMTC(h Handler, hwnd uintptr) (Controls, error) {
	if hwnd == 0 {
		return nil, errors.New("no window")
	}
	if err := combase.Load(); err != nil {
		return nil, err
	}
	s := &smtc{h: h, calls: make(chan func(), 32), done: make(chan struct{})}
	ready := make(chan error, 1)
	go s.run(hwnd, ready)
	if err := <-ready; err != nil {
		return nil, err
	}
	return s, nil
}

func (s *smtc) run(hwnd uintptr, ready chan<- error) {
	defer close(s.done)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const roInitMultithreaded = 1
	procRoInitialize.Call(roInitMultithreaded) // S_FALSE if already initialised: fine

	if err := s.init(hwnd); err != nil {
		s.release()
		ready <- err
		return
	}
	ready <- nil
	for f := range s.calls {
		f()
	}
	s.release()
}

func (s *smtc) init(hwnd uintptr) error {
	interop, err := activationFactory("Windows.Media.SystemMediaTransportControls", &iidSMTCInterop)
	if err != nil {
		return err
	}
	defer release(interop)
	// ISystemMediaTransportControlsInterop::GetForWindow(HWND, REFIID, void**)
	if err := vcall(interop, 6, hwnd, uintptr(unsafe.Pointer(&iidSMTC)), uintptr(unsafe.Pointer(&s.ctl))); err != nil {
		return fmt.Errorf("GetForWindow: %w", err)
	}
	if s.ctl2, err = queryInterface(s.ctl, &iidSMTC2); err != nil {
		s.ctl2 = nil // timeline/shuffle/repeat just won't show
	}
	if err := vcall(s.ctl, smtcGetDisplayUpdater, uintptr(unsafe.Pointer(&s.updater))); err != nil {
		return fmt.Errorf("DisplayUpdater: %w", err)
	}
	// MusicProperties is only available once the type is Music
	if err := vcall(s.updater, duPutType, typeMusic); err != nil {
		return fmt.Errorf("display type: %w", err)
	}
	if err := vcall(s.updater, duGetMusicProps, uintptr(unsafe.Pointer(&s.music))); err != nil {
		return fmt.Errorf("MusicProperties: %w", err)
	}

	s.delegate = newButtonDelegate(s.button)
	if err := vcall(s.ctl, smtcAddButtonPressed, uintptr(unsafe.Pointer(s.delegate)), uintptr(unsafe.Pointer(&s.token))); err != nil {
		return fmt.Errorf("add ButtonPressed: %w", err)
	}
	for _, slot := range []int{smtcPutIsEnabled, smtcPutIsPlayEnabled, smtcPutIsPauseEnabled, smtcPutIsStopEnabled} {
		putBool(s.ctl, slot, true)
	}
	vcall(s.ctl, smtcPutPlaybackStatus, statusStopped)
	return nil
}

func (s *smtc) release() {
	if s.ctl != nil && s.token != 0 {
		vcall(s.ctl, smtcRemButtonPressed, uintptr(s.token))
	}
	if s.delegate != nil {
		delegateRelease(s.delegate) // our initial reference
	}
	for _, p := range []unsafe.Pointer{s.music, s.updater, s.ctl2, s.ctl} {
		release(p)
	}
	s.music, s.updater, s.ctl2, s.ctl = nil, nil, nil, nil
}

func (s *smtc) button(b int32) {
	call := func(f func()) {
		if f != nil {
			f()
		}
	}
	switch b {
	case buttonPlay:
		if s.h.Play != nil {
			s.h.Play()
		} else {
			call(s.h.PlayPause)
		}
	case buttonPause:
		if s.h.Pause != nil {
			s.h.Pause()
		} else {
			call(s.h.PlayPause)
		}
	case buttonStop:
		call(s.h.Stop)
	case buttonNext:
		call(s.h.Next)
	case buttonPrevious:
		call(s.h.Prev)
	}
}

// do runs f on the WinRT thread, unless Close has run.
func (s *smtc) do(f func()) {
	defer func() { recover() }() // send on closed channel after Close
	select {
	case s.calls <- f:
	default:
		slog.Debug("smtc: update dropped (queue full)")
	}
}

func (s *smtc) Update(st State) {
	s.do(func() { s.apply(st) })
}

func (s *smtc) apply(st State) {
	if s.ctl == nil {
		return
	}
	status := map[Status]uintptr{Playing: statusPlaying, Paused: statusPaused, Stopped: statusStopped}[st.Status]
	if st.Track == nil {
		status = statusStopped
	}
	if status != map[Status]uintptr{Playing: statusPlaying, Paused: statusPaused, Stopped: statusStopped}[s.last.Status] || (st.Track == nil) != (s.last.Track == nil) {
		vcall(s.ctl, smtcPutPlaybackStatus, status)
	}
	if st.CanNext != s.last.CanNext || !s.hadTrack {
		putBool(s.ctl, smtcPutIsNextEnabled, st.CanNext)
	}
	if st.CanPrev != s.last.CanPrev || !s.hadTrack {
		putBool(s.ctl, smtcPutIsPrevEnabled, st.CanPrev)
	}
	if s.ctl2 != nil {
		if st.Shuffle != s.last.Shuffle || !s.hadTrack {
			putBool(s.ctl2, smtc2PutShuffle, st.Shuffle)
		}
		if st.Loop != s.last.Loop || !s.hadTrack {
			mode := map[Loop]uintptr{LoopNone: repeatNone, LoopTrack: repeatTrack, LoopPlaylist: repeatList}[st.Loop]
			vcall(s.ctl2, smtc2PutAutoRepeatMode, mode)
		}
	}

	switch {
	case st.Track == nil && s.hadTrack:
		vcall(s.updater, duClearAll)
		vcall(s.updater, duPutType, typeMusic)
		vcall(s.updater, duUpdate)
		s.hadTrack = false
	case st.Track != nil && (!s.hadTrack || *st.Track != s.lastTrack):
		s.showTrack(*st.Track)
		s.lastTrack, s.hadTrack = *st.Track, true
	}
	s.last = st
}

func (s *smtc) showTrack(t Track) {
	title := t.Title
	if title == "" {
		title = filepath.Base(t.Path)
	}
	putString(s.music, musicPutTitle, title)
	putString(s.music, musicPutArtist, t.Artist)
	putString(s.music, musicPutAlbumArtst, t.Artist)
	if m2, err := queryInterface(s.music, &iidMusicProps2); err == nil {
		putString(m2, music2PutAlbum, t.Album)
		release(m2)
	}
	s.setThumbnail(t.ArtPath)
	if err := vcall(s.updater, duUpdate); err != nil {
		slog.Warn("smtc: display update", "err", err)
	}
	s.timeline(t.Duration, 0)
}

// setThumbnail shows a local image file as the cover; "" clears it.
func (s *smtc) setThumbnail(path string) {
	if path == "" {
		vcall(s.updater, duPutThumbnail, 0)
		return
	}
	ref, err := streamRefFromFile(path)
	if err != nil {
		slog.Warn("smtc: cover art", "path", path, "err", err)
		vcall(s.updater, duPutThumbnail, 0)
		return
	}
	if err := vcall(s.updater, duPutThumbnail, uintptr(ref)); err != nil {
		slog.Warn("smtc: cover art", "path", path, "err", err)
	}
	release(ref)
}

// streamRefFromFile loads an image into memory and wraps it as a WinRT stream
// reference. (A file:// URI reference is accepted but never displayed for an
// unpackaged app, so the bytes are handed over instead.)
func streamRefFromFile(path string) (unsafe.Pointer, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 || len(data) > 16<<20 {
		return nil, fmt.Errorf("unusable image size %d", len(data))
	}
	// SHCreateMemStream copies the bytes into a COM IStream
	r, _, _ := procSHCreateMemStream.Call(uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
	if r == 0 {
		return nil, errors.New("SHCreateMemStream failed")
	}
	istream := *(*unsafe.Pointer)(unsafe.Pointer(&r)) // reinterpret, not convert
	defer release(istream)
	var ras unsafe.Pointer
	const bsosDefault = 0
	r, _, _ = procCreateRandomAccessOverSt.Call(uintptr(istream), bsosDefault, uintptr(unsafe.Pointer(&iidRandomAccessStream)), uintptr(unsafe.Pointer(&ras)))
	if err := hresult(r); err != nil {
		return nil, fmt.Errorf("CreateRandomAccessStreamOverStream: %w", err)
	}
	defer release(ras)
	statics, err := activationFactory("Windows.Storage.Streams.RandomAccessStreamReference", &iidStreamRefStatics)
	if err != nil {
		return nil, err
	}
	defer release(statics)
	var ref unsafe.Pointer
	if err := vcall(statics, refCreateFromStream, uintptr(ras), uintptr(unsafe.Pointer(&ref))); err != nil {
		return nil, fmt.Errorf("CreateFromStream: %w", err)
	}
	return ref, nil
}

// timeline sends the track length and position (seconds), shown as the
// progress bar in the overlay.
func (s *smtc) timeline(duration, pos float64) {
	if s.ctl2 == nil || duration <= 0 {
		return
	}
	tl, err := activateInstance("Windows.Media.SystemMediaTransportControlsTimelineProperties")
	if err != nil {
		return
	}
	defer release(tl)
	props, err := queryInterface(tl, &iidTimeline)
	if err != nil {
		return
	}
	defer release(props)
	ticks := func(sec float64) uintptr { return uintptr(int64(sec * 1e7)) } // TimeSpan: 100 ns units
	vcall(props, tlPutStart, 0)
	vcall(props, tlPutEnd, ticks(duration))
	vcall(props, tlPutMinSeek, 0)
	vcall(props, tlPutMaxSeek, ticks(duration))
	vcall(props, tlPutPos, ticks(min(max(pos, 0), duration)))
	vcall(s.ctl2, smtc2UpdateTimeline, uintptr(props))
}

// Position updates the overlay's progress on seeks; normal progress is
// extrapolated by Windows from the playback status.
func (s *smtc) Position(pos float64, seeked bool) {
	if !seeked {
		return
	}
	s.do(func() {
		if s.hadTrack {
			s.timeline(s.lastTrack.Duration, pos)
		}
	})
}

func (s *smtc) Close() error {
	defer func() { recover() }() // closed twice
	close(s.calls)
	<-s.done
	return nil
}
