package acceptance

import (
	"strings"
	"testing"
)

// [DIA-003]
func TestDIA003_PythonRepository(t *testing.T) {
	r := newRepo(t)
	base := r.commit(files{
		"mise.toml":      "[tools]\npython = \"3.14\"\n",
		"pyproject.toml": "[project]\nname = \"app\"\nversion = \"0\"\n",
		"src/README.md":  "base\n",
	}, "base")
	r.commit(files{
		"src/app/domain/model.py": "class Customer: pass\n" +
			"class Base: pass\n" +
			"class Child(Base): owner: Customer\n",
	}, "change")

	flow := "  model[\"app.domain.model\"]\n"
	class := "  class Base[\"app.domain.model.Base\"]\n" +
		"  class Child[\"app.domain.model.Child\"]\n" +
		"  class Customer[\"app.domain.model.Customer\"]\n" +
		"  Base <|-- Child\n" +
		"  Child --> Customer\n"
	path := t.TempDir() + "/spec.md"
	write(t, path, diaSpec(flow, class))

	code, out := run(t, r.dir, nil, harness, "diagram", "--repo", r.dir, "--spec", path, "--base", base)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0\n%s", code, out)
	}
	if !strings.Contains(out, "IDENTICAL") {
		t.Errorf("output lacks IDENTICAL:\n%s", out)
	}
	if !strings.Contains(out, "<|--") {
		t.Errorf("actual diagram lacks the inheritance <|--:\n%s", out)
	}
	if !strings.Contains(out, "-->") {
		t.Errorf("actual diagram lacks the field edge -->:\n%s", out)
	}
}
