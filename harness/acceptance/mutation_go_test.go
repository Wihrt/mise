package acceptance

import (
	"path/filepath"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// Slug mutation-go: MUT-002. A throwaway Go repository is assembled from the template tree of
// claude/skills/repo-tooling/templates (parts mutation and go), where `mise run mutation:go` is run against CHECK_BASE.

const (
	goMod    = "module example.com/calc\n\ngo 1.22\n"
	calcBase = "package calc\n\nfunc Name() string { return \"calc\" }\n"
	calcDbl  = calcBase + "\nfunc Double(x int) int { return x * 3 }\n"
	unitBase = "package calc\n\nimport \"testing\"\n\nfunc TestName(t *testing.T) {\n\tif Name() != \"calc\" {\n\t\tt.Fatal(\"name\")\n\t}\n}\n"
)

// goMise makes dir a Go repository of the template tree: the common mutation part and the Go part,
// with the go version this repository pins.
func goMise(t *testing.T, dir string) {
	t.Helper()
	fromTemplates(t, dir, "mutation", "go")
	mergeMise(t, dir, goPin(t))
	// the fixtures run the harness built from source: the published one the template pins is not installed
	var cfg map[string]any
	if err := toml.Unmarshal([]byte(read(t, filepath.Join(dir, "mise.toml"))), &cfg); err != nil {
		t.Fatal(err)
	}
	delete(cfg["tools"].(map[string]any), "github:Wihrt/mise")
	out, err := toml.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "mise.toml"), string(out))
	write(t, filepath.Join(dir, "mise.local.toml"), "[env]\n_.path = [\""+filepath.Dir(harness)+"\"]\n")
}

// mutationGo builds a Go repository whose first commit is CHECK_BASE, applies change in a second
// commit, runs `mise run mutation:go` and returns its exit code and output.
func mutationGo(t *testing.T, change files) (int, string) {
	t.Helper()
	r := newRepo(t)
	goMise(t, r.dir)
	r.write("go.mod", goMod)
	r.write("calc.go", calcBase)
	r.write("calc_test.go", unitBase)
	r.write(".gitignore", ".tdd\n")
	r.sh("git", "add", "-A")
	r.sh("git", "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "base")
	base := r.sh("git", "rev-parse", "HEAD")
	for name, content := range change {
		r.write(name, content)
	}
	r.sh("git", "add", "-A")
	r.sh("git", "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "change")
	return run(t, r.dir, []string{"CHECK_BASE=" + base}, "mise", "run", "mutation:go")
}

// [MUT-002]
func TestMUT002_UncheckedResultFails(t *testing.T) {
	code, out := mutationGo(t, files{
		"calc.go":      calcDbl,
		"calc_test.go": unitBase + "\nfunc TestDouble(t *testing.T) {\n\tDouble(2)\n}\n",
	})
	if code == 0 {
		t.Errorf("mutation:go succeeded although the unit test does not check the result:\n%s", out)
	}
}

// [MUT-002]
func TestMUT002_BinaryOnlyFails(t *testing.T) {
	code, out := mutationGo(t, files{
		"calc.go": calcDbl,
		"cmd/calc/main.go": "package main\n\nimport (\n\t\"fmt\"\n\n\t\"example.com/calc\"\n)\n\n" +
			"func main() { fmt.Println(calc.Double(2)) }\n",
		"e2e/e2e_test.go": "package e2e\n\nimport (\n\t\"os/exec\"\n\t\"path/filepath\"\n\t\"strings\"\n\t\"testing\"\n)\n\n" +
			"func TestBinary(t *testing.T) {\n\tbin := filepath.Join(t.TempDir(), \"calc\")\n" +
			"\tif out, err := exec.Command(\"go\", \"build\", \"-o\", bin, \"../cmd/calc\").CombinedOutput(); err != nil {\n\t\tt.Fatalf(\"build: %v\\n%s\", err, out)\n\t}\n" +
			"\tout, err := exec.Command(bin).Output()\n\tif err != nil {\n\t\tt.Fatal(err)\n\t}\n" +
			"\tif strings.TrimSpace(string(out)) != \"6\" {\n\t\tt.Fatalf(\"got %q\", out)\n\t}\n}\n",
	})
	if code == 0 {
		t.Errorf("mutation:go succeeded although only a binary-running test calls the function:\n%s", out)
	}
}

// [MUT-002]
func TestMUT002_CheckedResultSucceeds(t *testing.T) {
	code, out := mutationGo(t, files{
		"calc.go":      calcDbl,
		"calc_test.go": unitBase + "\nfunc TestDouble(t *testing.T) {\n\tif Double(2) != 6 {\n\t\tt.Fatal(\"double\")\n\t}\n}\n",
	})
	if code != 0 {
		t.Errorf("mutation:go failed although the unit test checks the result (exit %d):\n%s", code, out)
	}
}

// [MUT-002]
func TestMUT002_NoGoChangeSucceeds(t *testing.T) {
	code, out := mutationGo(t, files{"README.md": "hello\n"})
	if code != 0 {
		t.Errorf("mutation:go failed although no Go file changed (exit %d):\n%s", code, out)
	}
}
