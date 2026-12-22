package local

import (
	"bytes"
	"strings"
	"testing"
)

type dirtyGit struct {
	notGit bool
	// statusFails makes git status exit non-zero, as with an unreadable index.
	statusFails bool
	status string
}

func (g dirtyGit) Run(dir string, args ...string) (int, string) {
	switch {
	case g.notGit:
		return 128, ""
	case args[0] == "rev-parse":
		return 0, "/top\n"
	case strings.Join(args, " ") == "status --porcelain -uall":
		if g.statusFails {
			return 128, g.status
		}
		return 0, g.status
	}
	return 1, ""
}

type devices map[string]bool

func (d devices) IsCharDevice(path string) bool { return d[path] }

func TestDirtyRun(t *testing.T) {
	tests := []struct {
		name   string
		git    dirtyGit
		code   int
		stdout string
		fails  bool
	}{
		{"clean", dirtyGit{}, 0, "", false},
		{"decoys only", dirtyGit{status: "?? .mcp.json\n"}, 0, "", false},
		{"decoy and real file", dirtyGit{status: "?? .mcp.json\n?? note.txt\n M suivi.txt\n"}, 1, "note.txt\nsuivi.txt\n", false},
		{"not a repository", dirtyGit{notGit: true}, 2, "", true},
		{"status fails", dirtyGit{statusFails: true, status: " M suivi.txt\n"}, 2, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			code, err := NewDirty(tt.git, devices{"/top/.mcp.json": true}, &out).Run("r")
			if code != tt.code || out.String() != tt.stdout || (err != nil) != tt.fails {
				t.Fatalf("exit %d, out %q, err %v", code, out.String(), err)
			}
		})
	}
}
