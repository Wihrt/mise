package criteria

import (
	"reflect"
	"testing"
)

func TestIsDefinitionSource(t *testing.T) {
	cases := map[string]bool{
		"docs/superpowers/specs/x.md": true,
		"docs/superpowers/plans/x.md": true,
		"claude/docs/specs/x.md":      true,
		"specs/x.md":                  true,
		"docs/x.md":                   false,
		"specs/x.txt":                 false,
		"a/specs":                     false,
		"specs.md":                    false,
		"myspecs/x.md":                false,
	}
	for p, want := range cases {
		if got := IsDefinitionSource(p); got != want {
			t.Errorf("IsDefinitionSource(%q) = %v, want %v", p, got, want)
		}
	}
}

func TestParseDefinitions(t *testing.T) {
	text := "# T\n### ABC-000 — before\n## Critères d'acceptation\n\n### ABC-001 — one\n### ABC-002b — two\n### not an id — x\n### ABC-003 - hyphen\n```\n### ABC-004 — fenced\n```\n## Next\n### ABC-005 — after\n## Acceptance criteria\n### ABC-006 — english\n"
	want := []Definition{
		{"ABC-001", "s.md", 5}, {"ABC-002b", "s.md", 6}, {"ABC-006", "s.md", 15},
	}
	if got := ParseDefinitions("s.md", text); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestParseDefinitionsToleratesCRLF(t *testing.T) {
	got := ParseDefinitions("s.md", "## Critères d'acceptation\r\n### ABC-001 — one\r\n")
	if len(got) != 1 {
		t.Errorf("got %+v", got)
	}
}

func TestFindCitations(t *testing.T) {
	text := "// [ABC-001] and [XYZ-12b]\nnothing\n[ABC-1] [ABC-10] ABC-002 [ABC-003\n"
	want := []Citation{
		{"ABC-001", "f", 1}, {"XYZ-12b", "f", 1}, {"ABC-1", "f", 3}, {"ABC-10", "f", 3},
	}
	if got := FindCitations("f", text); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
