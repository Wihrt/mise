package acceptance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// GRM-007 (replaces GRM-004). Same fixture as PMU-005: a spy gremlins records its arguments
// then runs the real one.

// [GRM-007]
func TestGRM007_TemplateWidensAndSelectsTestsOnlyInFullRun(t *testing.T) {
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

	unleashOf := func(env ...string) string {
		t.Helper()
		_ = os.Remove(argsFile)
		_, out, errOut := runBoth(t, r.dir, env, "mise", "run", "--force", "mutation:go")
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
		lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
		if last := strings.TrimSpace(lines[len(lines)-1]); last != "PASS" && last != "FAIL" {
			t.Errorf("last line = %q, want the gate verdict PASS or FAIL\n%s", last, out)
		}
		return unleash
	}

	diff := unleashOf("CHECK_BASE=" + base)
	if strings.Contains(diff, "--cross-package") {
		t.Errorf("diff run: gremlins unleash arguments %q contain --cross-package", diff)
	}
	if strings.Contains(diff, "--test-selection") {
		t.Errorf("diff run: gremlins unleash arguments %q contain --test-selection", diff)
	}

	full := unleashOf("CHECK_BASE="+base, "MUTATION_FULL=1")
	if !strings.Contains(full, "--cross-package") {
		t.Errorf("full run: gremlins unleash arguments %q lack --cross-package", full)
	}
	if !strings.Contains(full, "--test-selection") {
		t.Errorf("full run: gremlins unleash arguments %q lack --test-selection", full)
	}
}
