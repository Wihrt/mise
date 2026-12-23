package gofunc

import (
	"maps"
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

func TestParseModFile(t *testing.T) {
	got := ParseModFile("module \"m\" // the module\r\n\ngo 1.24\n\nuse ./a\nuse (\n\t./b\n\t.\n)\n" +
		"require x.y/z v1.0.0\nreplace x.y/z => ./testdata/z\nreplace (\n\t\"a.b/c\" v1.0.0 => ../c // local\n\td.e/f => g.h/i v1.0.0\n)\n")
	if got.Module != "m" || !slices.Equal(got.Uses, []string{"./a", "./b", "."}) {
		t.Errorf("%+v", got)
	}
	if want := map[string]string{"x.y/z": "./testdata/z", "a.b/c": "../c"}; !maps.Equal(got.Replaces, want) {
		t.Errorf("replaces %v", got.Replaces)
	}
	if got := ParseModFile("module (\n\tm\n)\n"); got.Module != "m" {
		t.Errorf("block %+v", got)
	}
}
