package lint

import (
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Wihrt/mise/harness/internal/domain"
)

func TestForbiddenTable(t *testing.T) {
	cases := []struct {
		r    rune
		name string
	}{
		{0x200B, "ZERO WIDTH SPACE"}, {0x200C, "ZWNJ"}, {0x200D, "ZWJ"}, {0x200E, "LRM"}, {0x200F, "RLM"},
		{0x202A, "BIDI EMBEDDING/OVERRIDE"}, {0x202E, "BIDI EMBEDDING/OVERRIDE"},
		{0x2060, "WORD JOINER/INVISIBLE"}, {0x2064, "WORD JOINER/INVISIBLE"},
		{0x2066, "BIDI ISOLATE"}, {0x2069, "BIDI ISOLATE"},
		{0xFEFF, "BOM"},
		{0xE0000, "TAG"}, {0xE007F, "TAG"},
	}
	for _, c := range cases {
		name, bad := forbidden('a', c.r, 5)
		want := "U+" + strings.ToUpper(strings.TrimLeft(hex(c.r), "0")) + " " + c.name
		if !bad || name != want {
			t.Errorf("forbidden(%U) = %q, %v; want %q", c.r, name, bad, want)
		}
	}
	for _, r := range []rune{'a', 0x200A, 0x2010, 0x2029, 0x202F, 0x205F, 0x2065, 0x206A, 0xFEFE, 0xFF00, 0xDFFFF, 0xE0080, 0xE0100} {
		if name, bad := forbidden('a', r, 5); bad {
			t.Errorf("forbidden(%U) = %q, want allowed", r, name)
		}
	}
}

func hex(r rune) string {
	const digits = "0123456789ABCDEF"
	s := ""
	for ; r > 0; r >>= 4 {
		s = string(digits[r&15]) + s
	}
	for len(s) < 4 {
		s = "0" + s
	}
	return s
}

func TestBOMOnlyAtStartOfFile(t *testing.T) {
	if _, bad := forbidden('a', 0xFEFF, 0); bad {
		t.Error("a BOM at offset 0 is allowed")
	}
	if _, bad := forbidden('a', 0xFEFF, 1); !bad {
		t.Error("a BOM at offset 1 is refused")
	}
}

func TestZWJAfterPictograph(t *testing.T) {
	for _, prev := range []rune{0x2600, 0x27BF, 0x1F000, 0x1F468, 0x1FAFF} {
		if _, bad := forbidden(prev, 0x200D, 5); bad {
			t.Errorf("ZWJ after %U is allowed", prev)
		}
	}
	for _, prev := range []rune{'a', 0x25FF, 0x27C0, 0x1EFFF, 0x1FB00} {
		if _, bad := forbidden(prev, 0x200D, 5); !bad {
			t.Errorf("ZWJ after %U is refused", prev)
		}
	}
}

func TestUnicodeColumnsAreRunes(t *testing.T) {
	repo := fstest.MapFS{"docs/a.md": {Data: []byte("ok\né\u200bx\u202e\n")}}
	want := []domain.Problem{
		{File: "docs/a.md", Line: 2, Col: 2, Text: "U+200B ZERO WIDTH SPACE"},
		{File: "docs/a.md", Line: 2, Col: 4, Text: "U+202E BIDI EMBEDDING/OVERRIDE"},
	}
	if got := Unicode(repo, nil); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestUnicodeSkipsBinaryAndGit(t *testing.T) {
	repo := fstest.MapFS{
		"claude/bin":        {Data: []byte("a\x00\u200b")},
		"claude/nul-first":  {Data: []byte("\x00\u200b")},
		"claude/.git/x":     {Data: []byte("\u200b")},
		"docs/.git/y":       {Data: []byte("\u200b")},
		"docs/late-nul.txt": {Data: []byte(strings.Repeat("a", 8192) + "\x00\u200b")},
		"other/z.md":        {Data: []byte("\u200b")},
	}
	got := Unicode(repo, nil)
	if len(got) != 1 || got[0].File != "docs/late-nul.txt" {
		t.Errorf("got %v, want only docs/late-nul.txt", got)
	}
}

func TestUnicodeExplicitPaths(t *testing.T) {
	repo := fstest.MapFS{
		"docs/a.md": {Data: []byte("\u200b")},
		"docs/b.md": {Data: []byte("\u200b")},
	}
	got := Unicode(repo, []string{"docs/b.md", "docs/missing.md"})
	if len(got) != 2 || got[0].File != "docs/b.md" || got[0].Line != 1 || got[1].File != "docs/missing.md" || got[1].Line != 0 {
		t.Errorf("got %v", got)
	}
}
