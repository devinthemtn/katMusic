package library

import (
	"context"
	"path/filepath"
	"sort"
	"strings"
)

// VariousArtists is the artist shown for an album whose tracks are by
// several artists, none of them on most of it, and share no album artist.
const VariousArtists = "Various Artists"

// albumGroup is one album as listed: its display artist and its tracks.
type albumGroup struct {
	title, artist string
	tracks        []albumRow
	// byPath: the tracks come from several albums' tags, so their track
	// numbers clash; list them by file name, as the folder shows them
	byPath bool
}

type albumRow struct {
	id                               int64
	album, albumArtist, artist, path string
	root                             string // the library folder it's in
	year                             int
	duration                         float64
}

// groupAlbums sorts tracks into albums the way the library's folders lay
// them out:
//   - each folder of tracks is one album (CD1, CD2… subfolders count as
//     part of their parent), named by the album tag when all its tracks
//     share one and by the folder otherwise, and by the album artist all
//     its tracks share, else the artist of most of it, else VariousArtists;
//   - tracks loose in a library folder itself group by album tag and album
//     artist (or artist).
//
// Albums of the same title and artist are one, wherever they are: views
// and AlbumTracks know an album only by those. Names compare
// case-insensitively.
func groupAlbums(rows []albumRow) []*albumGroup {
	type folder struct {
		dir    string
		tracks []albumRow
	}
	folders := map[string]*folder{}
	var folderOrder []*folder
	var loose []albumRow
	for _, r := range rows {
		dir := albumDir(r.path)
		if r.root == "" || samePath(dir, r.root) {
			loose = append(loose, r)
			continue
		}
		k := strings.ToLower(filepath.Clean(dir))
		f := folders[k]
		if f == nil {
			f = &folder{dir: dir}
			folders[k] = f
			folderOrder = append(folderOrder, f)
		}
		f.tracks = append(f.tracks, r)
	}

	groups := map[string]*albumGroup{}
	var order []*albumGroup
	add := func(title, artist string, byPath bool, tracks ...albumRow) {
		key := strings.ToLower(title) + "\x00" + strings.ToLower(artist)
		g := groups[key]
		if g == nil {
			g = &albumGroup{title: title, artist: artist}
			groups[key] = g
			order = append(order, g)
		}
		g.tracks = append(g.tracks, tracks...)
		g.byPath = g.byPath || byPath
	}
	for _, f := range folderOrder {
		title, mixed := folderTitle(f.dir, f.tracks)
		add(title, folderArtist(f.tracks), mixed, f.tracks...)
	}
	for _, r := range loose {
		artist := r.albumArtist
		if artist == "" {
			artist = r.artist
		}
		add(r.album, artist, false, r)
	}
	return order
}

// folderTitle is the album tag every track has, or the folder's name (and
// mixed true).
func folderTitle(dir string, tracks []albumRow) (title string, mixed bool) {
	if t := tracks[0].album; t != "" {
		same := true
		for _, r := range tracks[1:] {
			if !strings.EqualFold(r.album, t) {
				same = false
				break
			}
		}
		if same {
			return t, false
		}
	}
	return filepath.Base(dir), true
}

// folderArtist is the album artist every track has, else the artist of
// more than half the tracks, else VariousArtists.
func folderArtist(tracks []albumRow) string {
	if a := tracks[0].albumArtist; a != "" {
		same := true
		for _, r := range tracks[1:] {
			if !strings.EqualFold(r.albumArtist, a) {
				same = false
				break
			}
		}
		if same {
			return a
		}
	}
	count := map[string]int{}
	name := map[string]string{}
	for _, r := range tracks {
		k := strings.ToLower(r.artist)
		count[k]++
		if _, ok := name[k]; !ok {
			name[k] = r.artist
		}
	}
	for k, n := range count {
		if k != "" && n*2 > len(tracks) {
			return name[k]
		}
	}
	return VariousArtists
}

func samePath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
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

// albumGroups groups all tracks into albums.
func (l *Library) albumGroups(ctx context.Context) ([]*albumGroup, error) {
	rows, err := l.db.QueryContext(ctx, `SELECT t.id, t.album, t.album_artist, t.artist, t.path, f.path, t.year, t.duration
		FROM tracks t JOIN folders f ON f.id = t.folder_id ORDER BY t.path`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all []albumRow
	for rows.Next() {
		var r albumRow
		if err := rows.Scan(&r.id, &r.album, &r.albumArtist, &r.artist, &r.path, &r.root, &r.year, &r.duration); err != nil {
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
	groups, err := l.albumGroups(ctx)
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

// AlbumTracks returns an album's tracks in disc/track order. artist and
// album are as Albums lists them (VariousArtists for a compilation, a
// folder's name for a folder of mixed album tags).
func (l *Library) AlbumTracks(ctx context.Context, artist, album string) ([]Track, error) {
	groups, err := l.albumGroups(ctx)
	if err != nil {
		return nil, err
	}
	var ids []any
	order := "disc_no, track_no, path"
	for _, g := range groups {
		if strings.EqualFold(g.artist, artist) && strings.EqualFold(g.title, album) {
			if g.byPath {
				order = "path"
			}
			for _, t := range g.tracks {
				ids = append(ids, t.id)
			}
		}
	}
	if len(ids) == 0 {
		return []Track{}, nil
	}
	return l.queryTracks(ctx, "SELECT "+trackCols+" FROM tracks WHERE id IN ("+strings.Repeat("?,", len(ids)-1)+"?) ORDER BY "+order, ids...)
}
