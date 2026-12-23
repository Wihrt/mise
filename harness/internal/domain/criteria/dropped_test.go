package criteria

import (
	"slices"
	"testing"
)

func TestDropped(t *testing.T) {
	base := ParseRegistry("**ABC-001 a**\n- Implemented by: `a_test.go`, `b_test.go`\n\n**ABC-002 b**\n- Implemented by: `c_test.go`\n")
	entry := func(id, proofs, replaces string) string {
		return "**" + id + " x**\n- Implemented by: " + proofs + "\n- Replaces: " + replaces + "\n\n"
	}
	kept := entry("ABC-002", "`c_test.go`", "")
	for name, c := range map[string]struct {
		head string
		want []string
	}{
		"a path added":            {entry("ABC-001", "`a_test.go`, `b_test.go`, `d_test.go`", "") + kept, nil},
		"a path repointed":        {entry("ABC-001", "`d_test.go`, `b_test.go`", "") + kept, []string{"a_test.go"}},
		"a path moved to another": {entry("ABC-001", "`a_test.go`", "") + entry("ABC-002", "`c_test.go`, `b_test.go`", ""), []string{"b_test.go"}},
		"an entry gone":           {kept, []string{"a_test.go", "b_test.go"}},
		"replaced, paths named":   {entry("ABC-003", "`a_test.go`, `b_test.go`", "ABC-001") + kept, nil},
		"replaced, a path left":   {entry("ABC-003", "`a_test.go`", "ABC-001") + kept, []string{"b_test.go"}},
		"replaced, still there":   {entry("ABC-001", "`a_test.go`", "") + entry("ABC-003", "`b_test.go`", "ABC-001") + kept, []string{"b_test.go"}},
		"no registry":             {"", []string{"a_test.go", "b_test.go", "c_test.go"}},
	} {
		if got := Dropped(base, ParseRegistry(c.head)); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
