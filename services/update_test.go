package services

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"katmusic/internal/config"
)

func TestNewerVersion(t *testing.T) {
	for _, tc := range []struct {
		current, latest string
		want            bool
	}{
		{"0.4.0", "0.5.0", true},
		{"0.4.0", "v0.4.1", true},
		{"v0.9.9", "1.0.0", true},
		{"0.10.0", "0.9.0", false}, // numeric, not string, order
		{"0.4.0", "0.4.0", false},
		{"0.5.0", "0.4.0", false},
		{"dev", "0.5.0", false},
		{"0.5.0-dev", "0.6.0", false},
		{"0.4.0", "0.5.0-rc1", false},
		{"0.4.0", "garbage", false},
		{"0.4", "0.5.0", false},
	} {
		if got := newerVersion(tc.current, tc.latest); got != tc.want {
			t.Errorf("newerVersion(%q, %q) = %v, want %v", tc.current, tc.latest, got, tc.want)
		}
	}
}

func TestCheckForUpdate(t *testing.T) {
	var ua string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ua = r.Header.Get("User-Agent")
		w.Write([]byte(`{"tag_name":"v0.5.0","html_url":"https://example.com/rel/v0.5.0"}`))
	}))
	defer srv.Close()

	u := NewUIService(config.Open(t.TempDir()))
	u.Version = "0.4.0"
	u.releasesURL = srv.URL

	got := u.CheckForUpdate()
	want := UpdateInfo{Available: true, Version: "0.5.0", URL: "https://example.com/rel/v0.5.0"}
	if got != want {
		t.Fatalf("CheckForUpdate() = %+v, want %+v", got, want)
	}
	if ua != "katMusic/0.4.0" {
		t.Errorf("User-Agent = %q", ua)
	}
	if u.LastUpdate() != want {
		t.Errorf("LastUpdate() = %+v", u.LastUpdate())
	}
	if u.cfg.Get().LastUpdateCheck.IsZero() {
		t.Error("LastUpdateCheck not recorded")
	}

	u.Version = "0.5.0"
	if got := u.CheckForUpdate(); got.Available {
		t.Errorf("up to date, got %+v", got)
	}
}

func TestCheckForUpdateError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "rate limited", http.StatusForbidden)
	}))
	defer srv.Close()

	u := NewUIService(config.Open(t.TempDir()))
	u.Version = "0.4.0"
	u.releasesURL = srv.URL
	if got := u.CheckForUpdate(); got.Available || got.Err == "" {
		t.Fatalf("got %+v, want an error", got)
	}
	if !u.cfg.Get().LastUpdateCheck.IsZero() {
		t.Error("a failed check shouldn't count as checked")
	}
}
