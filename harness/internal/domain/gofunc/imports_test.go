package gofunc

import (
	"slices"
	"testing"
)

func TestImports(t *testing.T) {
	src := "//go:build never\n\npackage a\n\nimport \"m/a\"\nimport (\n\t_ `m/b`\n\tx \"m/\\x63\"\n)\n\nfunc f( {\n"
	if got := Imports(src); !slices.Equal(got, []string{"m/a", "m/b", "m/c"}) {
		t.Errorf("imports %q", got)
	}
	if got := Imports("not go"); len(got) != 0 {
		t.Errorf("imports %q", got)
	}
}
