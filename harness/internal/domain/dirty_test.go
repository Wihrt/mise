package domain

import (
	"reflect"
	"testing"
)

func TestDirtyPaths(t *testing.T) {
	device := func(path string) bool { return path == ".mcp.json" || path == "a b.json" || path == "new" }
	tests := []struct {
		name, porcelain string
		want            []string
	}{
		{"one-letter path", "?? a\n", []string{"a"}},
		{"clean", "", nil},
		{"untracked device", "?? .mcp.json\n", nil},
		{"untracked regular file", "?? note.txt\n", []string{"note.txt"}},
		{"untracked device and regular file", "?? .mcp.json\n?? note.txt\n", []string{"note.txt"}},
		{"modified file", " M suivi.txt\n", []string{"suivi.txt"}},
		{"modified path that is a device", " M .mcp.json\n", []string{".mcp.json"}},
		{"rename gives the new path", "R  old.txt -> new\n", []string{"new"}},
		{"quoted untracked device", "?? \"a b.json\"\n", nil},
		{"quoted modified path", " M \"\\303\\251t\\303\\251.txt\"\n", []string{"été.txt"}},
		{"backticks are part of the name", "?? `.mcp.json`\n", []string{"`.mcp.json`"}},
		{"single quotes are part of the name", "?? 'new'\n", []string{"'new'"}},
		{"arrow in a name that is not a rename", "?? a -> b\n", []string{"a -> b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := DirtyPaths(tt.porcelain, device); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("DirtyPaths(%q) = %q, want %q", tt.porcelain, got, tt.want)
			}
		})
	}
}
