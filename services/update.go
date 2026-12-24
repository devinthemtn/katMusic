package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"katmusic/internal/config"
)

// EventUpdate tells both windows that a newer katMusic is out.
const EventUpdate = "ui:update"

func init() {
	application.RegisterEvent[UpdateInfo](EventUpdate)
}

// latestReleaseAPI is GitHub's "latest release" endpoint for katMusic.
var latestReleaseAPI = "https://api.github.com/repos/" + strings.TrimPrefix(RepoURL, "https://github.com/") + "/releases/latest"

// How often, and how soon after starting, katMusic looks for an update.
const (
	updateInterval   = 24 * time.Hour
	updateStartDelay = 15 * time.Second
)

// UpdateInfo is the result of an update check.
type UpdateInfo struct {
	Available bool   `json:"available"`
	Version   string `json:"version"` // the latest release, e.g. "0.5.0"
	URL       string `json:"url"`     // its release page
	Err       string `json:"err,omitempty"`
}

// ServiceStartup makes sure the main window opens on a connected display. It
// also looks for an update in the background shortly after the app starts, if
// that's turned on and the last look was a day ago or more.
func (u *UIService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	u.placeMainBeforeShow()
	go func() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(updateStartDelay):
		}
		c := u.cfg.Get()
		if !c.CheckUpdates || time.Since(c.LastUpdateCheck) < updateInterval {
			slog.Debug("update check skipped", "enabled", c.CheckUpdates, "last", c.LastUpdateCheck)
			return
		}
		u.CheckForUpdate()
	}()
	return nil
}

// CheckForUpdate asks GitHub for the latest release now. When it is newer
// than this build, both windows are told through EventUpdate too.
func (u *UIService) CheckForUpdate() UpdateInfo {
	info, err := u.fetchLatest()
	if err != nil {
		slog.Warn("update check", "err", err)
		return UpdateInfo{Err: "Couldn't reach GitHub to check for updates."}
	}
	u.cfg.Update(func(c *config.Config) { c.LastUpdateCheck = time.Now() })
	u.mu.Lock()
	u.update = info
	u.mu.Unlock()
	if info.Available {
		slog.Info("update available", "version", info.Version)
		if app := application.Get(); app != nil {
			app.Event.Emit(EventUpdate, info)
		}
	}
	return info
}

// LastUpdate returns the result of the last check this session, so a window
// opened later can show it.
func (u *UIService) LastUpdate() UpdateInfo {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.update
}

// SetCheckUpdates turns the daily update check on or off.
func (u *UIService) SetCheckUpdates(on bool) {
	u.cfg.Update(func(c *config.Config) { c.CheckUpdates = on })
	u.settingsChanged()
}

func (u *UIService) fetchLatest() (UpdateInfo, error) {
	url := u.releasesURL
	if url == "" {
		url = latestReleaseAPI
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return UpdateInfo{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "katMusic/"+u.versionOrDev())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return UpdateInfo{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return UpdateInfo{}, fmt.Errorf("GitHub answered %s", resp.Status)
	}
	var rel struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return UpdateInfo{}, err
	}
	if rel.TagName == "" {
		return UpdateInfo{}, errors.New("release has no tag")
	}
	latest := strings.TrimPrefix(rel.TagName, "v")
	return UpdateInfo{
		Available: newerVersion(u.versionOrDev(), latest),
		Version:   latest,
		URL:       rel.HTMLURL,
	}, nil
}

func (u *UIService) versionOrDev() string {
	if u.Version == "" {
		return "dev"
	}
	return u.Version
}

// newerVersion reports whether latest is a newer release than current. Both
// are "X.Y.Z", with or without a leading "v". A development build ("dev", or
// anything with a "-" suffix such as "0.5.0-dev") never asks to update, and
// neither does a version that doesn't parse.
func newerVersion(current, latest string) bool {
	if strings.Contains(current, "-") || strings.Contains(latest, "-") {
		return false
	}
	c, ok1 := parseVersion(current)
	l, ok2 := parseVersion(latest)
	if !ok1 || !ok2 {
		return false
	}
	for i := range c {
		if l[i] != c[i] {
			return l[i] > c[i]
		}
	}
	return false
}

func parseVersion(v string) ([3]int, bool) {
	var out [3]int
	parts := strings.Split(strings.TrimPrefix(strings.TrimSpace(v), "v"), ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}
