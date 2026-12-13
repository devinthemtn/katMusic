package library

import (
	"context"
	"path/filepath"
	"sort"
	"strings"
)

// VariousArtists is the artist shown for a compilation: an album whose
// tracks are by several artists and carry no album artist tag.
const VariousArtists = "Various Artists"

// albumGroup is one album as listed: its display artist and its tracks.
type albumGroup struct {
	title, artist string
	tracks        []albumRow
}

type albumRow struct {
	id                               int64
	album, albumArtist, artist, path string
	year                             int
	duration                         float64
}

// groupAlbums sorts tracks into albums the way people expect them:
//   - with an album artist tag, by album and album artist;
//   - otherwise, the tracks of an album found in one folder (CD1, CD2…
//     subfolders count as one) that are by several artists make one
//     compilation, shown as VariousArtists;
//   - otherwise by album and track artist, across folders, as before.
//
// Album and artist names compare case-insensitively.
func groupAlbums(rows []albumRow) []*albumGroup {
	type dirKey struct{ album, dir string }
	// which artists each untagged album has in each folder
	dirArtists := map[dirKey]map[string]bool{}
	for _, r := range rows {
		if r.albumArtist != "" || r.album == "" {
			continue
		}
		k := dirKey{strings.ToLower(r.album), albumDir(r.path)}
		if dirArtists[k] == nil {
			dirArtists[k] = map[string]bool{}
		}
		dirArtists[k][strings.ToLower(r.artist)] = true
	}

	groups := map[string]*albumGroup{}
	var order []*albumGroup
	for _, r := range rows {
		artist, key := r.artist, ""
		switch {
		case r.albumArtist != "":
			artist = r.albumArtist
			key = "a\x00" + strings.ToLower(r.album) + "\x00" + strings.ToLower(artist)
		case r.album != "" && len(dirArtists[dirKey{strings.ToLower(r.album), albumDir(r.path)}]) > 1:
			artist = VariousArtists
			key = "c\x00" + strings.ToLower(r.album) + "\x00" + albumDir(r.path)
		default:
			key = "a\x00" + strings.ToLower(r.album) + "\x00" + strings.ToLower(artist)
		}
		g := groups[key]
		if g == nil {
			g = &albumGroup{title: r.album, artist: artist}
			groups[key] = g
			order = append(order, g)
		}
		g.tracks = append(g.tracks, r)
	}
	return order
}

// albumDir is the folder an album lives in: a track's folder, or its parent
// for disc folders such as "CD2" or "Disc 1".
func albumDir(path string) string {
	dir := filepath.Dir(path)
	if discDir.MatchString(filepath.Base(dir)) {
		dir = filepath.Dir(dir)
	}
	return dir
}

func (g *albumGroup) summary() Album {
	a := Album{Title: g.title, Artist: g.artist, Tracks: len(g.tracks)}
	for i, t := range g.tracks {
		a.Year = max(a.Year, t.year)
		a.Duration += t.duration
		if i == 0 || t.path < a.ArtPath {
			a.ArtPath = t.path
		}
	}
	return a
}

// has reports whether one of the album's tracks is by artist (track artist
// or album artist).
func (g *albumGroup) has(artist string) bool {
	for _, t := range g.tracks {
		if strings.EqualFold(t.artist, artist) || strings.EqualFold(t.albumArtist, artist) {
			return true
		}
	}
	return strings.EqualFold(g.artist, artist)
}

// albumGroups groups the tracks whose album is one of albums (all tracks
// when albums is nil).
func (l *Library) albumGroups(ctx context.Context, albums []string) ([]*albumGroup, error) {
	q := "SELECT id, album, album_artist, artist, path, year, duration FROM tracks"
	var args []any
	if albums != nil {
		if len(albums) == 0 {
			return nil, nil
		}
		q += " WHERE album COLLATE NOCASE IN (" + strings.Repeat("?,", len(albums)-1) + "?)"
		for _, a := range albums {
			args = append(args, a)
		}
	}
	rows, err := l.db.QueryContext(ctx, q+" ORDER BY path", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all []albumRow
	for rows.Next() {
		var r albumRow
		if err := rows.Scan(&r.id, &r.album, &r.albumArtist, &r.artist, &r.path, &r.year, &r.duration); err != nil {
			return nil, err
		}
		all = append(all, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return groupAlbums(all), nil
}

// Albums lists albums, optionally only those with tracks by one artist (a
// compilation they appear on included), by artist then album, or by year
// when filtered to one artist. Albumless tracks come last.
func (l *Library) Albums(ctx context.Context, artist string) ([]Album, error) {
	var names []string
	if artist != "" {
		// only the albums this artist is on, but each whole, so a
		// compilation still counts every artist's tracks
		rows, err := l.db.QueryContext(ctx, "SELECT DISTINCT album FROM tracks WHERE "+artistExpr+" = ? COLLATE NOCASE OR artist = ? COLLATE NOCASE", artist, artist)
		if err != nil {
			return nil, err
		}
		names = []string{}
		for rows.Next() {
			var n string
			if err := rows.Scan(&n); err != nil {
				rows.Close()
				return nil, err
			}
			names = append(names, n)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	groups, err := l.albumGroups(ctx, names)
	if err != nil {
		return nil, err
	}
	out := []Album{}
	for _, g := range groups {
		if artist == "" || g.has(artist) {
			out = append(out, g.summary())
		}
	}
	lc := strings.ToLower
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if (a.Title == "") != (b.Title == "") {
			return b.Title == ""
		}
		if artist != "" && a.Year != b.Year {
			return a.Year < b.Year
		}
		if artist == "" && lc(a.Artist) != lc(b.Artist) {
			return lc(a.Artist) < lc(b.Artist)
		}
		return lc(a.Title) < lc(b.Title)
	})
	return out, nil
}

// AlbumTracks returns an album's tracks in disc/track order. artist is the
// album's artist as Albums lists it (VariousArtists for a compilation).
func (l *Library) AlbumTracks(ctx context.Context, artist, album string) ([]Track, error) {
	groups, err := l.albumGroups(ctx, []string{album})
	if err != nil {
		return nil, err
	}
	var ids []any
	for _, g := range groups {
		if strings.EqualFold(g.artist, artist) {
			for _, t := range g.tracks {
				ids = append(ids, t.id)
			}
		}
	}
	if len(ids) == 0 {
		return []Track{}, nil
	}
	return l.queryTracks(ctx, "SELECT "+trackCols+" FROM tracks WHERE id IN ("+strings.Repeat("?,", len(ids)-1)+"?) ORDER BY disc_no, track_no, path", ids...)
}
