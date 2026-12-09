package app

import (
	"strings"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain"
)

func TestConfigGuardAsksOnlyForFileEdits(t *testing.T) {
	g := NewConfigGuard()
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
