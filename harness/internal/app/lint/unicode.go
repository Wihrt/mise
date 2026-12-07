package lint

import (
	"bytes"
	"fmt"
	"io/fs"

	"github.com/Wihrt/mise/harness/internal/domain"
)

// binarySniff is the number of leading bytes searched for a NUL byte.
const binarySniff = 8192

// Unicode reports the invisible characters of the given files, or of every
// file under claude and docs (without .git) when paths is empty.
func Unicode(repo fs.FS, paths []string) []domain.Problem {
	if len(paths) == 0 {
		for _, root := range []string{"claude", "docs"} {
			_ = fs.WalkDir(repo, root, func(path string, d fs.DirEntry, err error) error {
				if err != nil {
					return nil
				}
				if d.IsDir() && d.Name() == ".git" {
					return fs.SkipDir
				}
				if !d.IsDir() {
					paths = append(paths, path)
				}
				return nil
			})
		}
	}
	var problems []domain.Problem
	for _, path := range paths {
		problems = append(problems, unicodeFile(repo, path)...)
	}
	return problems
}

// unicodeFile reports the forbidden characters of one text file.
func unicodeFile(repo fs.FS, path string) []domain.Problem {
	data, err := fs.ReadFile(repo, path)
	if err != nil {
		return []domain.Problem{{File: path, Text: err.Error()}}
	}
	if bytes.IndexByte(data[:min(len(data), binarySniff)], 0) >= 0 {
		return nil
	}
	var problems []domain.Problem
	line, col := 1, 0
	var prev rune
	for offset, r := range string(data) {
		col++
		if name, bad := forbidden(prev, r, offset); bad {
			problems = append(problems, domain.Problem{File: path, Line: line, Col: col, Text: name})
		}
		prev = r
		if r == '\n' {
			line++
			col = 0
		}
	}
	return problems
}

// invisibleRange is a range of invisible characters and the name reported for it.
type invisibleRange struct {
	lo, hi rune
	name   string
}

var invisibles = []invisibleRange{
	{0x200B, 0x200B, "ZERO WIDTH SPACE"},
	{0x200C, 0x200C, "ZWNJ"},
	{0x200D, 0x200D, "ZWJ"},
	{0x200E, 0x200E, "LRM"},
	{0x200F, 0x200F, "RLM"},
	{0x202A, 0x202E, "BIDI EMBEDDING/OVERRIDE"},
	{0x2060, 0x2064, "WORD JOINER/INVISIBLE"},
	{0x2066, 0x2069, "BIDI ISOLATE"},
	{0xFEFF, 0xFEFF, "BOM"},
	{0xE0000, 0xE007F, "TAG"},
}

// forbidden tells whether r, preceded by prev and found at byte offset
// offset of its file, is an invisible character to refuse.
func forbidden(prev, r rune, offset int) (string, bool) {
	if r == 0xFEFF && offset == 0 || r == 0x200D && pictograph(prev) {
		return "", false
	}
	for _, in := range invisibles {
		if r >= in.lo && r <= in.hi {
			return fmt.Sprintf("U+%04X %s", r, in.name), true
		}
	}
	return "", false
}

// pictograph tells whether r is a symbol or an emoji a ZWJ may join.
func pictograph(r rune) bool {
	return r >= 0x2600 && r <= 0x27BF || r >= 0x1F000 && r <= 0x1FAFF
}
