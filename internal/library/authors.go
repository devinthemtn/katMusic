package library

import (
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// AuthorShelf is one author in the Audiobooks view's Authors list: their
// series, then their books that aren't in one.
type AuthorShelf struct {
	Name   string   `json:"name"`
	Books  int      `json:"books"` // in series and not
	Series []Series `json:"series"`
	Other  []Book   `json:"other"` // books in no series
}

// Series is a series of books by an author, in reading order.
type Series struct {
	Name  string `json:"name"`
	Books []Book `json:"books"`
}

// authorSplit separates co-authors: "A, B", "A; B", "A & B", "A and B".
var authorSplit = regexp.MustCompile(`\s*[,;&]\s*|\s+and\s+`)

// genericFolder names hold an author's books, not a series:
// "William Gibson-Collection", "Terry Pratchett - Audiobooks".
var genericFolder = regexp.MustCompile(`(?i)^(collection|complete|books|audio ?books|works|library|misc|other|various)$`)

// Authors lists the books matching filter and search by author, and under
// each author by series. A series is the folder a book is in, when that
// folder holds several books and isn't the author's own folder; it's named
// like a book folder, minus the author ("William Gibson-Sprawl[1-3]" is
// "Sprawl"). A book by several authors is listed under each.
func (l *Library) Authors(filter BookFilter, search string) ([]AuthorShelf, error) {
	shown, err := l.Books(filter, search)
	if err != nil {
		return nil, err
	}
	if len(shown) == 0 {
		return []AuthorShelf{}, nil
	}
	// how many books each folder holds, across the whole library, so the
	// series don't change shape with the filter
	all, err := l.Books(BooksAll, "")
	if err != nil {
		return nil, err
	}
	inFolder := map[string]int{}
	for _, b := range all {
		inFolder[filepath.Dir(b.Path)]++
	}
	roots, err := l.bookRoots()
	if err != nil {
		return nil, err
	}

	type shelf struct {
		name   string
		series map[string]*Series // by folder
		other  []Book
		n      int
	}
	shelves := map[string]*shelf{}
	for _, b := range shown {
		authors := splitAuthors(b.Author)
		for _, a := range authors {
			key := norm(a)
			s := shelves[key]
			if s == nil {
				s = &shelf{name: a, series: map[string]*Series{}}
				shelves[key] = s
			}
			s.n++
			folder := filepath.Dir(b.Path)
			name := ""
			if folder != roots[b.ID] && inFolder[folder] > 1 {
				name = seriesName(filepath.Base(folder), authors)
			}
			if name == "" {
				s.other = append(s.other, b)
				continue
			}
			sr := s.series[folder]
			if sr == nil {
				sr = &Series{Name: name}
				s.series[folder] = sr
			}
			sr.Books = append(sr.Books, b)
		}
	}

	out := make([]AuthorShelf, 0, len(shelves))
	for _, s := range shelves {
		a := AuthorShelf{Name: s.name, Books: s.n, Series: []Series{}, Other: s.other}
		for _, sr := range s.series {
			// reading order: by folder name, naturally ("Book 2" < "Book 10")
			sort.SliceStable(sr.Books, func(i, j int) bool {
				return naturalLess(strings.ToLower(filepath.Base(sr.Books[i].Path)), strings.ToLower(filepath.Base(sr.Books[j].Path)))
			})
			a.Series = append(a.Series, *sr)
		}
		sort.SliceStable(a.Series, func(i, j int) bool {
			return naturalLess(strings.ToLower(a.Series[i].Name), strings.ToLower(a.Series[j].Name))
		})
		sort.SliceStable(a.Other, func(i, j int) bool {
			return naturalLess(strings.ToLower(a.Other[i].Title), strings.ToLower(a.Other[j].Title))
		})
		if a.Other == nil {
			a.Other = []Book{}
		}
		out = append(out, a)
	}
	sort.SliceStable(out, func(i, j int) bool {
		// unknown author last
		if (out[i].Name == "") != (out[j].Name == "") {
			return out[j].Name == ""
		}
		return naturalLess(strings.ToLower(out[i].Name), strings.ToLower(out[j].Name))
	})
	return out, nil
}

// splitAuthors is a book's authors, one or more; [""] if it has none.
func splitAuthors(author string) []string {
	var out []string
	seen := map[string]bool{}
	for _, a := range authorSplit.Split(author, -1) {
		a = strings.TrimSpace(a)
		if a != "" && !seen[norm(a)] {
			seen[norm(a)] = true
			out = append(out, a)
		}
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

// seriesName names a series folder, or returns "" when the folder is the
// author's own (just their name, or their name and "Collection" and such).
func seriesName(folder string, authors []string) string {
	var parts []string
	for i, a := range authors {
		p, _ := splitFolderName(folder, a)
		if i == 0 || len(p) < len(parts) {
			parts = p
		}
	}
	var keep []string
	for _, p := range parts {
		if !genericFolder.MatchString(p) {
			keep = append(keep, p)
		}
	}
	return strings.Join(keep, " - ")
}

// bookRoots maps each book to the audiobook folder it was found in.
func (l *Library) bookRoots() (map[int64]string, error) {
	rows, err := l.db.Query("SELECT b.id, f.path FROM books b JOIN book_folders f ON f.id = b.folder_id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var id int64
		var root string
		if err := rows.Scan(&id, &root); err != nil {
			return nil, err
		}
		out[id] = root
	}
	return out, rows.Err()
}
