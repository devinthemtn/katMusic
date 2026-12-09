//go:build linux

package media

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

// These tests talk to the real session bus and skip without one.
func session(t *testing.T) *dbus.Conn {
	t.Helper()
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		t.Skip("no session bus")
	}
	c, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Skip("session bus unavailable:", err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func TestMPRIS(t *testing.T) {
	server := session(t)
	client := session(t)

	calls := make(chan string, 16)
	rec := func(name string) func() { return func() { calls <- name } }
	h := Handler{
		PlayPause:   rec("playpause"),
		Next:        rec("next"),
		Prev:        rec("prev"),
		Stop:        rec("stop"),
		Raise:       rec("raise"),
		Seek:        func(o float64) { calls <- fmt.Sprintf("seek %.1f", o) },
		SetPosition: func(p float64) { calls <- fmt.Sprintf("pos %.1f", p) },
		SetVolume:   func(v float64) { calls <- fmt.Sprintf("vol %.2f", v) },
		SetShuffle:  func(on bool) { calls <- fmt.Sprintf("shuffle %v", on) },
		SetLoop:     func(l Loop) { calls <- "loop " + string(l) },
	}
	name := fmt.Sprintf("org.mpris.MediaPlayer2.katmusictest%d", os.Getpid())
	m, err := startOn(server, name, h)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()

	expect := func(want string) {
		t.Helper()
		select {
		case got := <-calls:
			if got != want {
				t.Fatalf("handler got %q, want %q", got, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("handler never got %q", want)
		}
	}

	obj := client.Object(name, objPath)
	get := func(iface, p string) any {
		t.Helper()
		v, err := obj.GetProperty(iface + "." + p)
		if err != nil {
			t.Fatalf("get %s: %v", p, err)
		}
		return v.Value()
	}

	// identity and the empty state
	if id := get(ifaceRoot, "Identity"); id != "katMusic" {
		t.Fatalf("Identity = %v", id)
	}
	if st := get(ifacePlayer, "PlaybackStatus"); st != "Stopped" {
		t.Fatalf("initial status %v", st)
	}

	// listen for PropertiesChanged before updating
	if err := client.AddMatchSignal(dbus.WithMatchObjectPath(objPath)); err != nil {
		t.Fatal(err)
	}
	signals := make(chan *dbus.Signal, 16)
	client.Signal(signals)

	track := &Track{Path: "/music/a b.mp3", Title: "Song", Artist: "Band", Album: "LP", Duration: 200, ArtPath: "/tmp/cover.jpg"}
	m.Update(State{Status: Playing, Track: track, Volume: 0.5, Loop: LoopPlaylist, CanNext: true})

	waitSignal := func(member string) *dbus.Signal {
		t.Helper()
		deadline := time.After(2 * time.Second)
		for {
			select {
			case s := <-signals:
				if s.Name == member {
					return s
				}
			case <-deadline:
				t.Fatalf("no %s signal", member)
			}
		}
	}
	waitSignal("org.freedesktop.DBus.Properties.PropertiesChanged")

	md := get(ifacePlayer, "Metadata").(map[string]dbus.Variant)
	if md["xesam:title"].Value() != "Song" || md["mpris:length"].Value() != int64(200e6) ||
		md["xesam:url"].Value() != "file:///music/a%20b.mp3" || md["mpris:artUrl"].Value() != "file:///tmp/cover.jpg" {
		t.Fatalf("metadata %v", md)
	}
	if a := md["xesam:artist"].Value().([]string); len(a) != 1 || a[0] != "Band" {
		t.Fatalf("artist %v", a)
	}
	if get(ifacePlayer, "PlaybackStatus") != "Playing" || get(ifacePlayer, "LoopStatus") != "Playlist" ||
		get(ifacePlayer, "Volume") != 0.5 || get(ifacePlayer, "CanGoNext") != true {
		t.Fatal("player properties not updated")
	}

	// methods reach the handler
	for _, c := range []struct{ method, want string }{
		{"PlayPause", "playpause"}, {"Next", "next"}, {"Previous", "prev"}, {"Stop", "stop"},
	} {
		if err := obj.Call(ifacePlayer+"."+c.method, 0).Err; err != nil {
			t.Fatalf("%s: %v", c.method, err)
		}
		expect(c.want)
	}
	if err := obj.Call(ifaceRoot+".Raise", 0).Err; err != nil {
		t.Fatal(err)
	}
	expect("raise")

	// Seek is relative, in microseconds
	if err := obj.Call(ifacePlayer+".Seek", 0, int64(-5_000_000)).Err; err != nil {
		t.Fatal(err)
	}
	expect("seek -5.0")

	// SetPosition with a stale track id is ignored; the right one works
	obj.Call(ifacePlayer+".SetPosition", 0, dbus.ObjectPath("/org/katmusic/track/stale"), int64(1e6))
	if err := obj.Call(ifacePlayer+".SetPosition", 0, md["mpris:trackid"].Value(), int64(42e6)).Err; err != nil {
		t.Fatal(err)
	}
	expect("pos 42.0")

	// writable properties
	if err := obj.SetProperty(ifacePlayer+".Volume", dbus.MakeVariant(0.25)); err != nil {
		t.Fatal(err)
	}
	expect("vol 0.25")
	if err := obj.SetProperty(ifacePlayer+".Shuffle", dbus.MakeVariant(true)); err != nil {
		t.Fatal(err)
	}
	expect("shuffle true")
	if err := obj.SetProperty(ifacePlayer+".LoopStatus", dbus.MakeVariant("Track")); err != nil {
		t.Fatal(err)
	}
	expect("loop Track")
	if err := obj.SetProperty(ifacePlayer+".LoopStatus", dbus.MakeVariant("Bogus")); err == nil {
		t.Fatal("invalid LoopStatus accepted")
	}

	// position is polled, seeks are signalled
	m.Position(12.5, false)
	if p := get(ifacePlayer, "Position"); p != int64(12_500_000) {
		t.Fatalf("Position %v", p)
	}
	m.Position(80, true)
	if s := waitSignal(ifacePlayer + ".Seeked"); s.Body[0] != int64(80e6) {
		t.Fatalf("Seeked %v", s.Body)
	}

	// introspection advertises Seek (not the Go name SeekBy)
	var xml string
	if err := obj.Call("org.freedesktop.DBus.Introspectable.Introspect", 0).Store(&xml); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(xml, `<method name="Seek">`) || strings.Contains(xml, "SeekBy") {
		t.Fatalf("introspection:\n%s", xml)
	}
}
