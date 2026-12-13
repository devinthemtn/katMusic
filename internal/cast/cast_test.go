package cast

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"errors"
	"math/big"
	"net"
	"sync"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"

	"katmusic/internal/player"
)

func TestMessageRoundTrip(t *testing.T) {
	m := message{Source: "sender-0", Dest: "receiver-0", Namespace: nsReceiver, Payload: `{"type":"GET_STATUS","requestId":1}`}
	var buf bytes.Buffer
	if err := writeFrame(&buf, m); err != nil {
		t.Fatal(err)
	}
	got, err := readFrame(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if got != m {
		t.Fatalf("got %+v, want %+v", got, m)
	}
}

func TestMessageBinaryPayloadRejected(t *testing.T) {
	b := appendVarintField(nil, 1, 0)
	b = appendStringField(b, 4, nsMedia)
	b = appendVarintField(b, 5, 1)
	if _, err := unmarshal(b); err == nil {
		t.Fatal("want an error for a binary payload")
	}
}

// fakeDevice is a Cast device that runs the Default Media Receiver.
type fakeDevice struct {
	t  *testing.T
	ln net.Listener

	mu      sync.Mutex
	conn    net.Conn
	loads   []map[string]any
	cmds    []string // media command types, in order
	failAll bool     // answer LOAD with LOAD_FAILED
	session int
}

func newFakeDevice(t *testing.T) *fakeDevice {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "fake-cast"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, _ := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}},
	})
	if err != nil {
		t.Fatal(err)
	}
	d := &fakeDevice{t: t, ln: ln}
	go d.serve()
	t.Cleanup(func() { ln.Close(); d.drop() })
	return d
}

func (d *fakeDevice) device() Device {
	a := d.ln.Addr().(*net.TCPAddr)
	return Device{ID: "fake", Name: "Fake speaker", Host: "127.0.0.1", Port: a.Port}
}

func (d *fakeDevice) serve() {
	for {
		c, err := d.ln.Accept()
		if err != nil {
			return
		}
		d.mu.Lock()
		d.conn = c
		d.mu.Unlock()
		go d.handle(c)
	}
}

// drop closes the connection, like a speaker losing power.
func (d *fakeDevice) drop() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.conn != nil {
		d.conn.Close()
	}
}

func (d *fakeDevice) send(src, ns string, payload map[string]any) {
	b, _ := json.Marshal(payload)
	d.mu.Lock()
	c := d.conn
	d.mu.Unlock()
	writeFrame(c, message{Source: src, Dest: senderID, Namespace: ns, Payload: string(b)})
}

func (d *fakeDevice) receiverStatus(reqID int) {
	d.send(receiverID, nsReceiver, map[string]any{
		"type": "RECEIVER_STATUS", "requestId": reqID,
		"status": map[string]any{
			"applications": []map[string]any{{"appId": defaultMediaReceiver, "sessionId": "sess-1", "transportId": "web-1"}},
			"volume":       map[string]any{"level": 0.4, "muted": false},
		},
	})
}

func (d *fakeDevice) mediaStatus(reqID int, state, idleReason string, at float64) {
	d.mu.Lock()
	session := d.session
	d.mu.Unlock()
	st := map[string]any{
		"mediaSessionId": session, "playerState": state, "currentTime": at, "playbackRate": 1,
		"media": map[string]any{"duration": 200.0},
	}
	if idleReason != "" {
		st["idleReason"] = idleReason
	}
	d.send("web-1", nsMedia, map[string]any{"type": "MEDIA_STATUS", "requestId": reqID, "status": []any{st}})
}

func (d *fakeDevice) handle(c net.Conn) {
	for {
		m, err := readFrame(c)
		if err != nil {
			return
		}
		var p map[string]any
		json.Unmarshal([]byte(m.Payload), &p)
		typ, _ := p["type"].(string)
		reqID := 0
		if f, ok := p["requestId"].(float64); ok {
			reqID = int(f)
		}
		switch {
		case m.Namespace == nsReceiver && (typ == "LAUNCH" || typ == "GET_STATUS"):
			d.receiverStatus(reqID)
		case m.Namespace == nsMedia && typ == "LOAD":
			d.mu.Lock()
			d.loads = append(d.loads, p)
			fail := d.failAll
			d.session++
			d.mu.Unlock()
			if fail {
				d.send("web-1", nsMedia, map[string]any{"type": "LOAD_FAILED", "requestId": reqID})
				continue
			}
			state := "PLAYING"
			if p["autoplay"] == false {
				state = "PAUSED"
			}
			at, _ := p["currentTime"].(float64)
			d.mediaStatus(reqID, state, "", at)
		case m.Namespace == nsMedia:
			d.mu.Lock()
			d.cmds = append(d.cmds, typ)
			d.mu.Unlock()
			switch typ {
			case "PAUSE":
				d.mediaStatus(reqID, "PAUSED", "", 10)
			case "PLAY":
				d.mediaStatus(reqID, "PLAYING", "", 10)
			}
		}
	}
}

// recorder collects an engine's callbacks.
type recorder struct {
	mu     sync.Mutex
	status []player.Status
	ended  int
	errs   []error
	lost   []error
}

func (r *recorder) callbacks() player.Callbacks {
	return player.Callbacks{
		OnStatus: func(s player.Status) { r.mu.Lock(); r.status = append(r.status, s); r.mu.Unlock() },
		OnEnded:  func() { r.mu.Lock(); r.ended++; r.mu.Unlock() },
		OnError:  func(_ string, err error) { r.mu.Lock(); r.errs = append(r.errs, err); r.mu.Unlock() },
	}
}

func (r *recorder) onLost(err error) { r.mu.Lock(); r.lost = append(r.lost, err); r.mu.Unlock() }

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func connect(t *testing.T, d *fakeDevice, r *recorder) *Engine {
	t.Helper()
	e, err := Connect(context.Background(), Config{
		Device: d.device(),
		Resolve: func(path string) (Media, error) {
			if path == "/music/song.wma" {
				return Media{}, errors.New("can't cast wma")
			}
			return Media{URL: "http://pc/t/x/" + path, ContentType: "audio/mpeg", Title: "Song", Duration: 180}, nil
		},
		Callbacks: r.callbacks(),
		OnLost:    r.onLost,
	})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestEngineLoadPauseFinish(t *testing.T) {
	d := newFakeDevice(t)
	r := &recorder{}
	e := connect(t, d, r)
	defer e.Close()

	waitFor(t, "receiver volume", func() bool { return e.Status().Volume == 40 })

	e.SetPaused(true) // before anything loads: the load starts paused
	if err := e.Load("/music/song.mp3", 12.5); err != nil {
		t.Fatal(err)
	}
	d.mu.Lock()
	load := d.loads[0]
	d.mu.Unlock()
	if load["autoplay"] != false || load["currentTime"] != 12.5 {
		t.Errorf("LOAD autoplay=%v currentTime=%v, want false and 12.5", load["autoplay"], load["currentTime"])
	}
	media := load["media"].(map[string]any)
	if media["contentId"] != "http://pc/t/x//music/song.mp3" || media["streamType"] != "BUFFERED" {
		t.Errorf("LOAD media = %v", media)
	}
	waitFor(t, "paused at 12.5", func() bool {
		st := e.Status()
		return st.Paused && !st.Idle && st.Path == "/music/song.mp3" && st.Duration == 200
	})

	e.SetPaused(false)
	waitFor(t, "PLAY sent", func() bool {
		d.mu.Lock()
		defer d.mu.Unlock()
		return len(d.cmds) > 0 && d.cmds[len(d.cmds)-1] == "PLAY"
	})
	waitFor(t, "playing", func() bool { return !e.Status().Paused && e.Position() >= 10 })

	d.mediaStatus(0, "IDLE", "FINISHED", 0)
	waitFor(t, "ended", func() bool { r.mu.Lock(); defer r.mu.Unlock(); return r.ended == 1 })
	if !e.Status().Idle {
		t.Error("want idle after the track finished")
	}
}

func TestEngineUnsupportedAndFailedLoads(t *testing.T) {
	d := newFakeDevice(t)
	r := &recorder{}
	e := connect(t, d, r)
	defer e.Close()

	e.Load("/music/song.wma", 0) // refused by Resolve
	waitFor(t, "resolve error", func() bool { r.mu.Lock(); defer r.mu.Unlock(); return len(r.errs) == 1 })

	d.mu.Lock()
	d.failAll = true
	d.mu.Unlock()
	e.Load("/music/song.mp3", 0) // refused by the device
	waitFor(t, "LOAD_FAILED error", func() bool { r.mu.Lock(); defer r.mu.Unlock(); return len(r.errs) == 2 })
}

func TestEngineLostAndClose(t *testing.T) {
	d := newFakeDevice(t)
	r := &recorder{}
	e := connect(t, d, r)
	d.drop()
	waitFor(t, "lost", func() bool { r.mu.Lock(); defer r.mu.Unlock(); return len(r.lost) == 1 })
	e.Close()

	// closing on purpose isn't "lost"
	r2 := &recorder{}
	e2 := connect(t, d, r2)
	e2.Close()
	time.Sleep(50 * time.Millisecond)
	r2.mu.Lock()
	defer r2.mu.Unlock()
	if len(r2.lost) != 0 {
		t.Errorf("OnLost called after Close: %v", r2.lost)
	}
}

func TestEngineOtherAppTakesOver(t *testing.T) {
	d := newFakeDevice(t)
	r := &recorder{}
	e := connect(t, d, r)
	defer e.Close()
	d.send(receiverID, nsReceiver, map[string]any{
		"type": "RECEIVER_STATUS",
		"status": map[string]any{
			"applications": []map[string]any{{"appId": "OTHER", "sessionId": "sess-2", "transportId": "web-2"}},
		},
	})
	waitFor(t, "lost", func() bool { r.mu.Lock(); defer r.mu.Unlock(); return len(r.lost) == 1 })
}

func TestDiscoverParsesResponse(t *testing.T) {
	inst := "Google-Nest-Mini-abc123._googlecast._tcp.local."
	host := "abc123.local."
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{Response: true, Authoritative: true})
	b.StartAnswers()
	rh := func(name string, typ dnsmessage.Type) dnsmessage.ResourceHeader {
		return dnsmessage.ResourceHeader{Name: dnsmessage.MustNewName(name), Type: typ, Class: dnsmessage.ClassINET, TTL: 120}
	}
	b.PTRResource(rh(castService, dnsmessage.TypePTR), dnsmessage.PTRResource{PTR: dnsmessage.MustNewName(inst)})
	b.StartAdditionals()
	b.TXTResource(rh(inst, dnsmessage.TypeTXT), dnsmessage.TXTResource{TXT: []string{"id=abc123", "fn=Kitchen speaker", "md=Google Nest Mini"}})
	b.SRVResource(rh(inst, dnsmessage.TypeSRV), dnsmessage.SRVResource{Port: 8009, Target: dnsmessage.MustNewName(host)})
	b.AResource(rh(host, dnsmessage.TypeA), dnsmessage.AResource{A: [4]byte{192, 168, 1, 50}})
	pkt, err := b.Finish()
	if err != nil {
		t.Fatal(err)
	}
	r := newRecords()
	r.add(pkt)
	r.add(pkt) // a repeat answer isn't a second device
	devs := r.devices()
	want := Device{ID: "abc123", Name: "Kitchen speaker", Model: "Google Nest Mini", Host: "192.168.1.50", Port: 8009}
	if len(devs) != 1 || devs[0] != want {
		t.Fatalf("devices = %+v, want [%+v]", devs, want)
	}
	if devs[0].Group() {
		t.Error("a Nest Mini isn't a group")
	}
}
