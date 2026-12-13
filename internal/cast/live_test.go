package cast

import (
	"bytes"
	"context"
	"encoding/binary"
	"math"
	"net"
	"net/http"
	"os"
	"testing"
	"time"
)

// TestLiveDiscover searches the real network. It's skipped unless
// KATMUSIC_CAST_TEST=1, as it needs Cast devices on the LAN (and doesn't work
// from WSL2 in NAT mode: build it for Windows and run it there, see README).
func TestLiveDiscover(t *testing.T) {
	if os.Getenv("KATMUSIC_CAST_TEST") != "1" {
		t.Skip("set KATMUSIC_CAST_TEST=1 to search the network for Cast devices")
	}
	devs, err := Discover(context.Background(), 4*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range devs {
		t.Logf("%-30s %-24s %s:%d group=%v", d.Name, d.Model, d.Host, d.Port, d.Group())
	}
	if len(devs) == 0 {
		t.Error("no Cast devices answered")
	}
}

// TestLivePlay plays a 3-second tone on the speaker named by
// KATMUSIC_CAST_PLAY (e.g. "Office speaker"), at its current volume, and
// checks that it starts and finishes. It serves the tone itself, so the
// firewall must let the speaker connect in.
func TestLivePlay(t *testing.T) {
	name := os.Getenv("KATMUSIC_CAST_PLAY")
	if name == "" {
		t.Skip("set KATMUSIC_CAST_PLAY to a speaker's name to play a tone on it")
	}
	devs, err := Discover(context.Background(), 4*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	var dev *Device
	for i := range devs {
		if devs[i].Name == name {
			dev = &devs[i]
		}
	}
	if dev == nil {
		t.Fatalf("no speaker named %q", name)
	}

	// serve the tone on the address the speaker reaches us on
	c, err := net.Dial("udp4", net.JoinHostPort(dev.Host, "9"))
	if err != nil {
		t.Fatal(err)
	}
	ip := c.LocalAddr().(*net.UDPAddr).IP.String()
	c.Close()
	ln, err := net.Listen("tcp", net.JoinHostPort(ip, "0"))
	if err != nil {
		t.Fatal(err)
	}
	wav := tone(3, 440)
	fetched := make(chan struct{}, 8)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case fetched <- struct{}{}:
		default:
		}
		w.Header().Set("Content-Type", "audio/wav")
		http.ServeContent(w, r, "", time.Now(), bytes.NewReader(wav))
	})}
	go srv.Serve(ln)
	defer srv.Close()

	r := &recorder{}
	e, err := Connect(context.Background(), Config{
		Device: *dev,
		Resolve: func(string) (Media, error) {
			return Media{URL: "http://" + ln.Addr().String() + "/tone.wav", ContentType: "audio/wav", Title: "katMusic test tone", Duration: 3}, nil
		},
		Callbacks: r.callbacks(),
		OnLost:    r.onLost,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	t.Logf("connected; volume %.0f%%", e.Status().Volume)
	if err := e.Load("/tone.wav", 0); err != nil {
		t.Fatal(err)
	}
	select {
	case <-fetched:
	case <-time.After(15 * time.Second):
		t.Fatal("the speaker never fetched the file (firewall?)")
	}
	deadline := time.Now().Add(20 * time.Second)
	for {
		r.mu.Lock()
		ended, errs, lost := r.ended, r.errs, r.lost
		r.mu.Unlock()
		switch {
		case ended > 0:
			t.Logf("finished; status %+v", e.Status())
			return
		case len(errs) > 0:
			t.Fatalf("playback error: %v", errs)
		case len(lost) > 0:
			t.Fatalf("lost the speaker: %v", lost)
		case time.Now().After(deadline):
			t.Fatalf("no FINISHED; status %+v", e.Status())
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// tone returns a mono 16-bit WAV of secs seconds at freq Hz, fading in and out.
func tone(secs, freq float64) []byte {
	const rate = 44100
	n := int(secs * rate)
	var b bytes.Buffer
	le := func(v any) { binary.Write(&b, binary.LittleEndian, v) }
	b.WriteString("RIFF")
	le(uint32(36 + 2*n))
	b.WriteString("WAVEfmt ")
	le(uint32(16))
	le(uint16(1))
	le(uint16(1))
	le(uint32(rate))
	le(uint32(rate * 2))
	le(uint16(2))
	le(uint16(16))
	b.WriteString("data")
	le(uint32(2 * n))
	for i := range n {
		env := math.Min(1, math.Min(float64(i), float64(n-i))/(0.1*rate))
		le(int16(0.3 * env * 32767 * math.Sin(2*math.Pi*freq*float64(i)/rate)))
	}
	return b.Bytes()
}
