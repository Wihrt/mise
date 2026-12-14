package acceptance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Slug mutation-template: PMU-005. The Go template task is run in a throwaway module; a spy
// gremlins records its arguments then runs the real one, and the built harness is on PATH.

const (
	condBase = "package calc\n\nfunc Name() string { return \"calc\" }\n"
	condPos  = condBase + "\nfunc Pos(x int) bool { return x > 0 }\n"
	condTest = unitBase + "\nfunc TestPos(t *testing.T) {\n\tif !Pos(1) || Pos(0) || Pos(-1) {\n\t\tt.Fatal(\"pos\")\n\t}\n}\n"
)

// [PMU-005]
func TestPMU005_TemplatePassesTheGateAndSetsTheTimeout(t *testing.T) {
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
	// the spy comes first on the PATH of every task, ahead of the tool directories of mise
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

	code, out, errOut := runBoth(t, r.dir, []string{"CHECK_BASE=" + base, "MUTATION_TIMEOUT_COEFFICIENT=7"}, "mise", "run", "mutation:go")
	t.Logf("stderr:\n%s", errOut)

	got, err := os.ReadFile(argsFile) //nolint:gosec // G304: fixture
	if err != nil {
		t.Fatalf("gremlins was never run: %v\n%s", err, out)
	}
	if !strings.Contains(string(got), "--timeout-coefficient 7") {
		t.Errorf("gremlins arguments %q lack --timeout-coefficient 7", got)
	}
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if last := strings.TrimSpace(lines[len(lines)-1]); last != "PASS" {
		t.Errorf("last line = %q, want PASS\n%s", last, out)
	}
	if code != 0 {
		t.Errorf("exit %d, want 0\n%s", code, out)
	}
}
