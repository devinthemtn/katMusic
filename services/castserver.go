package services

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// castTypes maps the extensions a Cast device can play to their MIME types.
// The rest (WMA, APE, WavPack, AIFF, MKA) can't be cast. ALAC hides in .m4a
// and fails on the device instead; that's reported as a playback error.
var castTypes = map[string]string{
	".mp3":  "audio/mpeg",
	".flac": "audio/flac",
	".ogg":  "audio/ogg",
	".oga":  "audio/ogg",
	".opus": "audio/ogg",
	".m4a":  "audio/mp4",
	".m4b":  "audio/mp4",
	".mp4":  "audio/mp4",
	".aac":  "audio/aac",
	".wav":  "audio/wav",
}

// castContentType returns the MIME type to cast path with, or an error if a
// Cast device can't play it.
func castContentType(path string) (string, error) {
	ext := strings.ToLower(filepath.Ext(path))
	if t, ok := castTypes[ext]; ok {
		return t, nil
	}
	return "", fmt.Errorf("speakers can't play %s files", strings.TrimPrefix(ext, "."))
}

// maxCastTokens bounds the token table; past it the table starts afresh
// (the queue is re-registered as it plays).
const maxCastTokens = 10000

// castServer serves audio files and their cover art to Cast devices, which
// fetch what they play over HTTP. It listens on one LAN address only, and
// serves only files handed to it, under random tokens, so it can't be used
// to read anything else on the machine.
type castServer struct {
	ln   net.Listener
	srv  *http.Server
	base string // "http://192.168.1.20:41234"
	ip   string

	mu     sync.Mutex
	paths  map[string]string // token → path
	tokens map[string]string // path → token
}

// startCastServer listens on ip (the address the speakers reach us on).
func startCastServer(ip string) (*castServer, error) {
	ln, err := net.Listen("tcp", net.JoinHostPort(ip, "0"))
	if err != nil {
		return nil, err
	}
	s := &castServer{
		ln:     ln,
		base:   "http://" + ln.Addr().String(),
		ip:     ip,
		paths:  map[string]string{},
		tokens: map[string]string{},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /t/{token}/{name}", s.serveTrack)
	mux.HandleFunc("GET /a/{token}", s.serveCover)
	s.srv = &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go s.srv.Serve(ln)
	return s, nil
}

// close stops the server.
func (s *castServer) close() { s.srv.Close() }

// token returns path's token, making one if needed.
func (s *castServer) token(path string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if t, ok := s.tokens[path]; ok {
		return t
	}
	if len(s.paths) >= maxCastTokens {
		s.paths, s.tokens = map[string]string{}, map[string]string{}
	}
	var b [16]byte
	rand.Read(b[:])
	t := hex.EncodeToString(b[:])
	s.paths[t], s.tokens[path] = path, t
	return t
}

func (s *castServer) lookup(token string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.paths[token]
	return p, ok
}

// trackURL returns the URLs a device fetches path and its cover from.
func (s *castServer) trackURL(path string) (track, cover string) {
	t := s.token(path)
	return s.base + "/t/" + t + "/" + url.PathEscape(filepath.Base(path)), s.base + "/a/" + t
}

func (s *castServer) serveTrack(w http.ResponseWriter, r *http.Request) {
	path, ok := s.lookup(r.PathValue("token"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	ct, err := castContentType(path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnsupportedMediaType)
		return
	}
	f, err := os.Open(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", ct)
	// Range requests: the device seeks by fetching from an offset.
	http.ServeContent(w, r, "", fi.ModTime(), f)
}

func (s *castServer) serveCover(w http.ResponseWriter, r *http.Request) {
	path, ok := s.lookup(r.PathValue("token"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	serveArt(w, r, path)
}

// localIPFor returns this machine's address on the route to host: the
// address a device at host can reach us on. (Dialing UDP sends nothing.)
func localIPFor(host string) (string, error) {
	c, err := net.Dial("udp4", net.JoinHostPort(host, "9"))
	if err != nil {
		return "", err
	}
	defer c.Close()
	a, ok := c.LocalAddr().(*net.UDPAddr)
	if !ok || a.IP.IsUnspecified() {
		return "", errors.New("no route to the speaker")
	}
	return a.IP.String(), nil
}
