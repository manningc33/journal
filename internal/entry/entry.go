// Package entry maps between dates and the on-disk layout of journal files.
package entry

import (
	"fmt"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/manningc33/journal/internal/datefmt"
)

type Entry struct {
	Date time.Time
	Dir  string // absolute directory containing the entry
	Path string // absolute path to the entry file
}

func For(root string, date time.Time, f Format) Entry {
	rel := f.Render(f.Dir, date)
	name := f.Render(f.File, date)
	dir := filepath.Join(root, filepath.FromSlash(rel))
	return Entry{Date: date, Dir: dir, Path: filepath.Join(dir, name)}
}

// Header plus two blank lines: the cursor opens on line 3.
func (e Entry) NewContents(f Format, past bool) string {
	header := f.Header
	if past {
		header = f.HeaderPast
	}
	return f.Render(header, e.Date) + "\n\n\n"
}

// DateFromPath validates the path by re-deriving it from the parsed date and
// comparing, since parsing alone accepts a wrong weekday or an impossible date.
func DateFromPath(root, file string, f Format) (time.Time, error) {
	abs, err := filepath.Abs(file)
	if err != nil {
		return time.Time{}, err
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return time.Time{}, err
	}
	rel, err := filepath.Rel(absRoot, abs)
	if err != nil {
		return time.Time{}, err
	}
	rel = filepath.ToSlash(rel)
	if strings.HasPrefix(rel, "../") {
		return time.Time{}, fmt.Errorf("%s is outside the journal directory %s", file, root)
	}

	date, err := dateFromRel(rel, f)
	if err != nil {
		return time.Time{}, fmt.Errorf("%s is not a valid journal entry", abs)
	}
	return date, nil
}

// dateFromRel is the single definition of a valid entry path. rel is
// slash-separated and relative to the journal root.
func dateFromRel(rel string, f Format) (time.Time, error) {
	rel = path.Clean(rel)
	pattern := f.pathPattern()

	if date, err := datefmt.Parse(pattern, rel); err == nil && path.Clean(f.RelPath(date)) == rel {
		return date, nil
	}

	// Variant entry (`today -n`): strip the numeric suffix, parse the canonical
	// form, then confirm the name really is a variant of it.
	relDir, name := splitLast(rel)
	if canon := stripTrailingDigits(name); canon != name {
		if date, err := datefmt.Parse(pattern, relDir+canon); err == nil {
			wantDir, wantName := splitLast(path.Clean(f.RelPath(date)))
			if _, ok := VariantNum(name, wantName); ok && wantDir == relDir {
				return date, nil
			}
		}
	}

	return time.Time{}, fmt.Errorf("%s is not a valid journal entry", rel)
}

// VariantName inserts n before the extension for n >= 2: "28-sun.md" becomes
// "28-sun2.md".
func VariantName(canonical string, n int) string {
	if n <= 1 {
		return canonical
	}
	ext := filepath.Ext(canonical)
	return canonical[:len(canonical)-len(ext)] + strconv.Itoa(n) + ext
}

// The canonical name is variant 1.
func VariantNum(name, canonical string) (int, bool) {
	if name == canonical {
		return 1, true
	}
	ext := filepath.Ext(canonical)
	stem := canonical[:len(canonical)-len(ext)]
	if !strings.HasPrefix(name, stem) || !strings.HasSuffix(name, ext) {
		return 0, false
	}
	mid := name[len(stem) : len(name)-len(ext)]
	if !allDigits(mid) {
		return 0, false
	}
	if n, err := strconv.Atoi(mid); err == nil && n >= 2 {
		return n, true
	}
	return 0, false
}

func stripTrailingDigits(name string) string {
	ext := filepath.Ext(name)
	stem := name[:len(name)-len(ext)]
	i := len(stem)
	for i > 0 && isDigit(stem[i-1]) {
		i--
	}
	return stem[:i] + ext
}

func splitLast(rel string) (dir, name string) {
	if i := strings.LastIndex(rel, "/"); i >= 0 {
		return rel[:i+1], rel[i+1:]
	}
	return "", rel
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isDigit(s[i]) {
			return false
		}
	}
	return true
}
