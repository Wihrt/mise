package app

import (
	"strings"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain"
)

type existing map[string]bool

func (e existing) Exists(path string) bool { return e[path] }

func TestConfigGuardAsksOnlyForFileEdits(t *testing.T) {
	g := NewConfigGuard(existing{".github/workflows/ci.yml": true, "main.go": true})
	if got := g.Evaluate(domain.Request{Tool: "Bash", Path: ".github/workflows/ci.yml"}); got.Verdict != domain.Allow {
		t.Errorf("Bash: verdict %v, want Allow", got.Verdict)
	}
	if got := g.Evaluate(domain.Request{Tool: "Write", Path: "main.go"}); got.Verdict != domain.Allow {
		t.Errorf("Write main.go: verdict %v, want Allow", got.Verdict)
	}
	got := g.Evaluate(domain.Request{Tool: "Write", Path: ".github/workflows/ci.yml"})
	if got.Verdict != domain.Ask || !strings.Contains(got.Reason, ".github/workflows/ci.yml is a quality configuration file") {
		t.Errorf("Write workflow: %+v, want Ask naming the path", got)
	}
}

func TestConfigGuardAsksOnlyForExistingFile(t *testing.T) {
	g := NewConfigGuard(existing{"/repo/pyproject.toml": true, "/abs/ruff.toml": true})
	cases := []struct {
		path string
		want domain.Verdict
	}{
		{"pyproject.toml", domain.Ask},
		{"/abs/ruff.toml", domain.Ask},
		{"/repo/.coveragerc", domain.Allow},
		{"ruff.toml", domain.Allow},
	}
	for _, c := range cases {
		if got := g.Evaluate(domain.Request{Tool: "Write", Path: c.path, Cwd: "/repo"}); got.Verdict != c.want {
			t.Errorf("%s: verdict %v, want %v", c.path, got.Verdict, c.want)
		}
	}
}
