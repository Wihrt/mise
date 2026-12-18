package criteria

import (
	"reflect"
	"testing"
)

func TestIDPrefix(t *testing.T) {
	if got := ID("ABC-001").Prefix(); got != "ABC" {
		t.Errorf("Prefix = %q, want ABC", got)
	}
	if got := ID("A1B-12a").Prefix(); got != "A1B" {
		t.Errorf("Prefix = %q, want A1B", got)
	}
}

func TestParseRegistryReadsEntriesAndFields(t *testing.T) {
	text := "# Registry\n\n**ABC-001 Title**\n- Given a\n- Implemented by: `tests/a.go`, `tests/b.go`\n- Replaces: ABC-000, XYZ-12b\n\n**ABC-002 Other**\n- Implemented by: `c.go`\n"
	want := Registry{Entries: []Entry{
		{ID: "ABC-001", Line: 3, Proofs: []string{"tests/a.go", "tests/b.go"}, Replaces: []ID{"ABC-000", "XYZ-12b"}},
		{ID: "ABC-002", Line: 8, Proofs: []string{"c.go"}},
	}}
	if got := ParseRegistry(text); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestParseRegistryToleratesCRLFAndTrailingSpaces(t *testing.T) {
	text := "**ABC-001 Title**  \r\n- Implemented by: `a.go`  \r\n- Replaces: ABC-000  \r\n"
	want := Registry{Entries: []Entry{{ID: "ABC-001", Line: 1, Proofs: []string{"a.go"}, Replaces: []ID{"ABC-000"}}}}
	if got := ParseRegistry(text); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestParseRegistryNormalizesPaths(t *testing.T) {
	text := "**ABC-001 T**\n- Implemented by: `./tests/a.go`, `tests/b.go.`, ``, `x//y.go`\n"
	got := ParseRegistry(text).Entries[0].Proofs
	want := []string{"tests/a.go", "tests/b.go", "x/y.go"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Proofs = %v, want %v", got, want)
	}
}

func TestParseRegistryEntryEndsAtHeading(t *testing.T) {
	text := "**ABC-001 T**\n## Next\n- Implemented by: `a.go`\n- Replaces: ABC-000\n"
	e := ParseRegistry(text).Entries[0]
	if len(e.Proofs) != 0 || len(e.Replaces) != 0 {
		t.Errorf("fields after a heading were read: %+v", e)
	}
}

func TestParseRegistryIgnoresFencedCode(t *testing.T) {
	text := "```markdown\n**ABC-001 T**\n- Implemented by: `a.go`\n```\n**ABC-002 T**\n```\n- Implemented by: `b.go`\n```\n- Implemented by: `c.go`\n"
	got := ParseRegistry(text)
	if len(got.Entries) != 1 || got.Entries[0].ID != "ABC-002" || !reflect.DeepEqual(got.Entries[0].Proofs, []string{"c.go"}) {
		t.Errorf("got %+v", got)
	}
}

func TestParseRegistryIgnoresLinesBeforeTheFirstEntry(t *testing.T) {
	got := ParseRegistry("- Implemented by: `a.go`\n- Replaces: ABC-001\n")
	if len(got.Entries) != 0 {
		t.Errorf("got %+v", got)
	}
}

func TestParseRegistryEntryLineNeedsTitleAndClosing(t *testing.T) {
	for _, line := range []string{"**ABC-001**", "**abc-001 T**", "ABC-001 T", "**ABC-001 T"} {
		if got := ParseRegistry(line); len(got.Entries) != 0 {
			t.Errorf("%q read as an entry", line)
		}
	}
}

func TestParseRegistryPlanned(t *testing.T) {
	text := "**ABC-001 A**\n- Planned by: `./docs/plans/p.md`.\n**ABC-002 B**\n- Planned by:\n**ABC-003 C**\n- Planned by: `docs/plans/q.md`\n```\n**ABC-004 D**\n- Planned by: `docs/plans/z.md`\n```\n"
	reg := ParseRegistry(text)
	if got := reg.Entries[0].Plans; !reflect.DeepEqual(got, []string{"docs/plans/p.md"}) {
		t.Errorf("plans = %v", got)
	}
	if got := reg.Entries[1].Plans; len(got) != 0 {
		t.Errorf("no path: plans = %v", got)
	}
	if len(reg.Entries) != 3 {
		t.Errorf("entries = %d", len(reg.Entries))
	}
	if got := reg.Planned(); got != 2 {
		t.Errorf("Planned = %d, want 2", got)
	}
}
