package library

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"katmusic/internal/meta"
)

// Book titles and authors.
//
// Scanning stores what the tags say (tag_title, tag_author). The title and
// author shown are then worked out from those, the folder names and the
// user's own edits (user_title, user_author), for all the books in an
// audiobook folder at once, because books in one series folder are decided
// together:
//
//   - A tag title that doesn't contain the book's own name, from its folder
//     name, is wrong ("Amber 06" in "Roger Zelazny - Amber Book 08 - Sign of
//     Chaos"). Then every book in that series folder gets the title from its
//     folder name, minus the author and junk ("Amber Book 08 - Sign of
//     Chaos"), so a series reads, and sorts, the same way throughout.
//   - When most books in a series folder have one author, a book whose folder
//     name starts with that author gets it, whatever its own tag says.
//   - The user's edits win over both.

// segSep splits folder names into parts: a hyphen with a space on either
// side ("A - B", "Discworld 39 -Snuff", "2012- A Blink").
var segSep = regexp.MustCompile(`\s+-\s*|\s*-\s+`)

// bracketed is a (…), […] or {…} group: narrators, bitrates, sizes.
var bracketed = regexp.MustCompile(`\([^()]*\)|\[[^\[\]]*\]|\{[^{}]*\}`)

// junkWord is a trailing word in a folder name that isn't part of the
// title: a bitrate (32k, 128kbps), a size (179mb) or a time (12.58.21).
// Also a range of book numbers (1-5) and words like "chaptered".
var junkWord = regexp.MustCompile(`(?i)^(\d+k(bps)?|\d+(\.\d+)?[mg]b|\d+(\.\d+){2,}|\d+-\d+|chaptered|unabridged|abridged)$`)

var yearOnly = regexp.MustCompile(`^\d{4}$`)

// folderParts splits a book's folder (or single file) name into the parts
// of its title, leaving out bracketed groups, a lone year, junk words and
// any part that is just the author's name.
func folderParts(name, author string) []string {
	parts, _ := splitFolderName(name, author)
	return parts
}

// splitFolderName is folderParts, also saying whether the name is
// structured ("Author - Series 02 - Title": two or more parts before any
// were left out). Only a structured name says what the book is called: a
// plain one ("Sea Story") may just be a label.
func splitFolderName(name, author string) (parts []string, structured bool) {
	name = bracketed.ReplaceAllString(name, " ")
	raw := segSep.Split(name, -1)
	if len(raw) == 1 && strings.Contains(name, "-") {
		// "William Gibson-Sprawl-#1-Neuromancer": bare hyphens separate,
		// except in a number range ("The Long Earth 1-5")
		raw = splitBareHyphens(name)
	}
	structured = len(raw) > 1
	authorWords := wordSet(author)
	var out []string
	for _, p := range raw {
		words := strings.Fields(p)
		for len(words) > 0 && junkWord.MatchString(words[len(words)-1]) {
			words = words[:len(words)-1]
		}
		p = strings.Join(words, " ")
		if p == "" || yearOnly.MatchString(p) {
			continue
		}
		if len(authorWords) > 0 && sameWords(wordSet(p), authorWords) {
			continue // "Roger Zelazny", or "Rothfuss Patrick" for "Patrick Rothfuss"
		}
		out = append(out, p)
	}
	return out, structured
}

// splitBareHyphens splits at hyphens, but not those between two digits.
func splitBareHyphens(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] != '-' {
			continue
		}
		if i > 0 && i+1 < len(s) && isDigit(s[i-1]) && isDigit(s[i+1]) {
			continue
		}
		out = append(out, s[start:i])
		start = i + 1
	}
	return append(out, s[start:])
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// norm lowercases s and keeps only letters and digits, single-spaced, so
// "All Tomorrow's Parties" matches "All Tomorrows Parties" and "H.G." "H G".
func norm(s string) string {
	var b strings.Builder
	space := false
	for _, r := range strings.ToLower(s) {
		switch {
		case r == '\'' || r == '’':
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			space = false
			b.WriteRune(r)
		default:
			space = true
		}
	}
	return b.String()
}

func wordSet(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(norm(s)) {
		m[w] = true
	}
	return m
}

func sameWords(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for w := range a {
		if !b[w] {
			return false
		}
	}
	return true
}

type bookNames struct {
	id                    int64
	path                  string
	tagTitle, tagAuthor   string
	userTitle, userAuthor string
	title, author         string // what's stored now
}

// baseName is the name a book's title can come from: its folder, or its
// file without the extension.
func (b *bookNames) baseName() string {
	base := filepath.Base(b.path)
	if meta.IsAudio(b.path) { // a single-file book
		base = strings.TrimSuffix(base, filepath.Ext(base))
	}
	return base
}

// resolveNames works out the title and author shown for each book; books
// are grouped by the folder they're in (a series), except for those directly
// in the audiobook folder root, which are unrelated.
func resolveNames(root string, books []*bookNames) {
	groups := map[string][]*bookNames{}
	for _, b := range books {
		parent := filepath.Dir(b.path)
		if parent == root {
			parent = b.path // a group of its own
		}
		groups[parent] = append(groups[parent], b)
	}
	for _, g := range groups {
		// authors: the series' majority author for books named after it
		counts := map[string]int{}
		names := map[string]string{}
		for _, b := range g {
			if k := norm(b.tagAuthor); k != "" {
				counts[k]++
				names[k] = b.tagAuthor
			}
		}
		majority := ""
		for k, n := range counts {
			if len(g) >= 3 && n*2 > len(g) {
				majority = names[k]
			}
		}
		authors := make([]string, len(g))
		for i, b := range g {
			a := b.tagAuthor
			if majority != "" && norm(a) != norm(majority) && strings.HasPrefix(norm(b.baseName()), norm(majority)) {
				a = majority
			}
			authors[i] = a
		}

		// titles: folder names for the whole series if any tag is wrong
		folderTitles := make([]string, len(g))
		useFolder := false
		for i, b := range g {
			parts, structured := splitFolderName(b.baseName(), authors[i])
			if len(parts) == 0 {
				continue
			}
			folderTitles[i] = strings.Join(parts, " - ")
			own := norm(parts[len(parts)-1])
			if structured && b.tagTitle != "" && !strings.Contains(norm(b.tagTitle), own) {
				useFolder = true
			}
		}
		for i, b := range g {
			b.title, b.author = b.tagTitle, authors[i]
			if (useFolder || b.title == "") && folderTitles[i] != "" {
				b.title = folderTitles[i]
			}
			if b.title == "" {
				b.title = b.baseName()
			}
			if b.userTitle != "" {
				b.title = b.userTitle
			}
			if b.userAuthor != "" {
				b.author = b.userAuthor
			}
		}
	}
}

// retitleBooks recomputes the shown title and author of every book in an
// audiobook folder, and stores those that changed.
func (l *Library) retitleBooks(root string) (changed bool, err error) {
	rows, err := l.db.Query(`
		SELECT id, path, tag_title, tag_author, user_title, user_author, title, author
		FROM books WHERE folder_id = (SELECT id FROM book_folders WHERE path = ?)`, root)
	if err != nil {
		return false, err
	}
	var books []*bookNames
	old := map[int64][2]string{}
	for rows.Next() {
		b := &bookNames{}
		if err := rows.Scan(&b.id, &b.path, &b.tagTitle, &b.tagAuthor, &b.userTitle, &b.userAuthor, &b.title, &b.author); err != nil {
			rows.Close()
			return false, err
		}
		old[b.id] = [2]string{b.title, b.author}
		books = append(books, b)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return false, err
	}
	resolveNames(root, books)
	tx, err := l.db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	for _, b := range books {
		if old[b.id] == [2]string{b.title, b.author} {
			continue
		}
		if _, err := tx.Exec("UPDATE books SET title = ?, author = ? WHERE id = ?", b.title, b.author, b.id); err != nil {
			return false, err
		}
		changed = true
	}
	return changed, tx.Commit()
}

// SetBookNames sets the user's own title and author for a book; an empty
// value goes back to the automatic one. They're kept across rescans.
func (l *Library) SetBookNames(id int64, title, author string) error {
	var root string
	err := l.db.QueryRow(`
		SELECT f.path FROM books b JOIN book_folders f ON f.id = b.folder_id WHERE b.id = ?`, id).Scan(&root)
	if errors.Is(err, sql.ErrNoRows) {
		return os.ErrNotExist
	}
	if err != nil {
		return err
	}
	if _, err := l.db.Exec("UPDATE books SET user_title = ?, user_author = ? WHERE id = ?",
		strings.TrimSpace(title), strings.TrimSpace(author), id); err != nil {
		return err
	}
	_, err = l.retitleBooks(root)
	return err
}
