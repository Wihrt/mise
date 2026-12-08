package acceptance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Slug gremlins-080: GRM-004. Same fixture as PMU-005: a spy gremlins records its arguments
// then runs the real one.

func TestGRM004_TemplateCallsGremlinsCrossPackageWithoutTestSelection(t *testing.T) {
	spy := t.TempDir()
	argsFile := filepath.Join(spy, "args")
	script := "#!/usr/bin/env bash\n" +
		"printf '%s\\n' \"$*\" >> " + argsFile + "\n" +
		"self=$(dirname \"$0\")\n" +
		"IFS=: read -ra dirs <<< \"$PATH\"\n" +
		"for d in \"${dirs[@]}\"; do\n" +
		"  [ \"$d\" = \"$self\" ] && continue\n" +
		"  [ -x \"$d/gremlins\" ] && exec \"$d/gremlins\" \"$@\"\n" +
		"done\n" +
		"echo 'real gremlins not found' >&2; exit 127\n"
	if err := os.WriteFile(filepath.Join(spy, "gremlins"), []byte(script), 0o755); err != nil { //nolint:gosec // G306: test executable
		t.Fatal(err)
	}
	harnessDir := filepath.Dir(harness)

	r := newRepo(t)
	goMise(t, r.dir)
	r.write("mise.local.toml", "[env]\n_.path = [\""+spy+"\", \""+harnessDir+"\"]\n")
	r.write("go.mod", goMod)
	r.write("calc.go", condBase)
	r.write("calc_test.go", unitBase)
	r.write(".gitignore", ".tdd\nmise.local.toml\n")
	r.sh("git", "add", "-A")
	r.sh("git", "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "base")
	base := r.sh("git", "rev-parse", "HEAD")
	r.write("calc.go", condPos)
	r.write("calc_test.go", condTest)
	r.sh("git", "add", "-A")
	r.sh("git", "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "change")

	_, out, errOut := runBoth(t, r.dir, []string{"MUTATION_BASE=" + base}, "mise", "run", "mutation:go")
	t.Logf("stderr:\n%s", errOut)

	got, err := os.ReadFile(argsFile) //nolint:gosec // G304: fixture
	if err != nil {
		t.Fatalf("gremlins was never run: %v\n%s", err, out)
	}
	var unleash string
	for _, l := range strings.Split(string(got), "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "unleash") {
			unleash = l
		}
	}
	if unleash == "" {
		t.Fatalf("no gremlins unleash call in %q", got)
	}
	if !strings.Contains(unleash, "--cross-package") {
		t.Errorf("gremlins unleash arguments %q lack --cross-package", unleash)
	}
	if strings.Contains(unleash, "--test-selection") {
		t.Errorf("gremlins unleash arguments %q contain --test-selection", unleash)
	}
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if last := strings.TrimSpace(lines[len(lines)-1]); last != "PASS" && last != "FAIL" {
		t.Errorf("last line = %q, want the gate verdict PASS or FAIL\n%s", last, out)
	}
}
