package acceptance

import (
	"path/filepath"
	"strings"
	"testing"
)

// [PMU-006] The architecture test refuses a package named differently from its directory.
func TestPMU006_ArchTestRefusesPackageNamedUnlikeItsDir(t *testing.T) {
	mod := t.TempDir()
	write(t, filepath.Join(mod, "go.mod"), "module example.com/fixture\n\ngo 1.24\n")
	write(t, filepath.Join(mod, "cmd/app/main.go"), "package main\n\nfunc main() {}\n")
	write(t, filepath.Join(mod, "internal/domain/domain.go"), "package domain\n")
	write(t, filepath.Join(mod, "internal/app/app.go"), "package app\n")
	write(t, filepath.Join(mod, "internal/adapters/http/http.go"), "package httpadapter\n")
	write(t, filepath.Join(mod, "tests/architecture/arch_test.go"),
		read(t, "../../claude/skills/hexagonal-go/templates/arch_test.go"))

	code, stdout, stderr := runBoth(t, mod, nil, "go", "test", "-count=1", "./tests/architecture/...")
	out := stdout + stderr
	if code == 0 {
		t.Fatalf("go test passed, want a failure; output:\n%s", out)
	}
	for _, want := range []string{"internal/adapters/http", "httpadapter"} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not name %q:\n%s", want, out)
		}
	}
}
