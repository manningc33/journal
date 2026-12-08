// Package entry maps between dates and the on-disk layout of journal files.
package entry

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/manningc33/journal/internal/config"
	"github.com/manningc33/journal/internal/datefmt"
)

type Entry struct {
	Date time.Time
	Dir  string // absolute directory containing the entry
	Path string // absolute path to the entry file
}

func For(root string, date time.Time, f config.FormatConfig) Entry {
	rel := f.Render(f.Dir, date)
	name := f.Render(f.File, date)
	dir := filepath.Join(root, filepath.FromSlash(rel))
	return Entry{Date: date, Dir: dir, Path: filepath.Join(dir, name)}
}

// Header plus two blank lines: the cursor opens on line 3.
func (e Entry) NewContents(f config.FormatConfig) string {
	return f.Render(f.Header, e.Date) + "\n\n\n"
}

// DateFromPath validates the path by re-deriving it from the parsed date and
// comparing, since parsing alone accepts a wrong weekday or an impossible date.
func DateFromPath(root, path string, f config.FormatConfig) (time.Time, error) {
	abs, err := filepath.Abs(path)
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
		return time.Time{}, fmt.Errorf("%s is outside the journal directory %s", path, root)
	}

	pattern := f.Dir + "/" + f.File

	if date, err := datefmt.Parse(pattern, rel); err == nil {
		if filepath.Clean(For(absRoot, date, f).Path) == filepath.Clean(abs) {
			return date, nil
		}
	}

	// Variant entry (`today -n`): strip the numeric suffix, parse the canonical
	// form, then confirm the name really is a variant of it.
	relDir, name := splitLast(rel)
	if canon := stripTrailingDigits(name); canon != name {
		if date, err := datefmt.Parse(pattern, relDir+canon); err == nil {
			want := For(absRoot, date, f)
			if _, ok := VariantNum(name, filepath.Base(want.Path)); ok &&
				filepath.Clean(filepath.Dir(want.Path)) == filepath.Clean(filepath.Dir(abs)) {
				return date, nil
			}
		}
	}

	return time.Time{}, fmt.Errorf("%s is not a valid journal entry", abs)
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
	for i > 0 && stem[i-1] >= '0' && stem[i-1] <= '9' {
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
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
