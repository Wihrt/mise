package acceptance

import (
	"path/filepath"
	"strings"
	"testing"
)

// [OUT-010]
func TestOUT010_MonorepoIsJudgedFolderByFolder(t *testing.T) {
	dir := monorepoTooled(t, []string{"billing", "orders"}, map[string]string{"orders": "mutation"})

	code, out := tooling(t, dir)

	var untooled int
	for _, l := range lines(out) {
		if !strings.HasPrefix(l, "MISSING") {
			continue
		}
		if strings.Contains(l, "orders") {
			untooled++
		}
		if strings.Contains(l, "billing") {
			t.Errorf("MISSING line carries the other service: %q", l)
		}
	}
	if untooled == 0 {
		t.Errorf("no MISSING line carries the folder orders:\n%s", out)
	}
	ends(t, code, out, 1, "FAIL")
}

// [OUT-012]
func TestOUT012_AFolderOutsideConfigRootsIsReported(t *testing.T) {
	dir := monorepoTooled(t, []string{"billing", "orders"}, nil)
	mutate(t, dir, func(dir string) {
		write(t, filepath.Join(dir, "extra", "stack.toml"), "[project]\ntools = []\nlayout = \"single\"\n")
	})

	code, out := tooling(t, dir)

	found := false
	for _, l := range lines(out) {
		found = found || (strings.HasPrefix(l, "MISSING") && strings.Contains(l, "extra") && strings.Contains(l, "config_roots"))
	}
	if !found {
		t.Errorf("no MISSING line carries the folder extra and config_roots:\n%s", out)
	}
	ends(t, code, out, 1, "FAIL")
}

// withoutShell takes the shell requirement away from a folder of a monorepo: its pins, its hook and its
// task file lint:shell.
func withoutShell(t *testing.T, dir, folder string) {
	t.Helper()
	prefix := ""
	if folder != "" {
		prefix = folder + "/"
	}
	edit(t, dir, prefix+"mise.toml", "shellcheck = \"0.11.0\"\nshfmt = \"3.14.1\"\n", "")
	edit(t, dir, prefix+".pre-commit-config.yaml", shellHook, "")
	run1(t, dir, "git", "rm", "-q", prefix+"mise-tasks/lint/shell")
}

// withoutTaskFiles turns every task file of a Go service of monorepoTooled into a hollow task of its mise.toml
// (a description and no command), so the folder has no file under mise-tasks/ and no shell requirement.
func withoutTaskFiles(t *testing.T, dir, service string) {
	t.Helper()
	withoutShell(t, dir, service)
	run1(t, dir, "git", "rm", "-rq", service+"/mise-tasks")
	var tasks strings.Builder
	for _, name := range []string{"setup", "lint", "lint:go", "test:unit", "test:acceptance", "mutation"} {
		tasks.WriteString(miseTask(name, "Hollow "+name, ""))
	}
	write(t, filepath.Join(dir, service, "mise.toml"), "[tools]\njq = \"1.8.2\"\nprek = \"0.5.10\"\n"+goMiseTools+"\n"+tasks.String()+
		miseTask("test", "Run the tests", `run = [{ task = "test:unit" }]`)+
		miseTask("check", "The gate of a feature", "run = [\n  { tasks = [\"lint\", \"test\"] },\n  { tasks = [\"mutation\", \"test:acceptance\"] },\n]"))
	regenDocs(t, filepath.Join(dir, service))
}

// noMissing fails the test when a line of the output starts with MISSING and the prefix.
func noMissing(t *testing.T, out, prefix string) {
	t.Helper()
	for _, l := range lines(out) {
		if strings.HasPrefix(l, "MISSING "+prefix) {
			t.Errorf("unexpected line %q:\n%s", l, out)
		}
	}
}

// [OUT-017]
func TestOUT017_EachFolderOfAMonorepoWiresItsOwnTaskFiles(t *testing.T) {
	t.Run("root and services all wired", func(t *testing.T) {
		dir := monorepoTooled(t, []string{"billing", "orders"}, nil)

		code, out := tooling(t, dir)
		for _, row := range []string{"OK shell", "OK billing/shell", "OK orders/shell"} {
			if !requirementLine(out, row) {
				t.Errorf("the row %q is not OK:\n%s", row, out)
			}
		}
		ends(t, code, out, 0, "PASS")
	})
	t.Run("a service without a shell hook of its own", func(t *testing.T) {
		dir := monorepoTooled(t, []string{"billing", "orders"}, nil)
		mutate(t, dir, func(dir string) {
			edit(t, dir, "orders/.pre-commit-config.yaml", shellHook, "")
		})

		code, out := tooling(t, dir)
		if !requirementLine(out, "MISSING orders/shell:") {
			t.Errorf("no MISSING orders/shell line:\n%s", out)
		}
		if !requirementLine(out, "OK shell") || !requirementLine(out, "OK billing/shell") {
			t.Errorf("the root and the other service must stay OK:\n%s", out)
		}
		noMissing(t, out, "billing/")
		noMissing(t, out, "shell")
		ends(t, code, out, 1, "FAIL")
	})
	t.Run("a root without task files has no shell requirement", func(t *testing.T) {
		dir := monorepoTooled(t, []string{"billing", "orders"}, nil)
		mutate(t, dir, func(dir string) {
			withoutShell(t, dir, "")
			run1(t, dir, "git", "rm", "-rq", "mise-tasks")
			for _, name := range []string{"setup", "lint"} {
				editMise(t, dir, "[tasks.test]", "[tasks."+name+"]\ndescription = \"Compose "+name+"\"\n\n[tasks.test]")
			}
		})

		code, out := tooling(t, dir)
		noMissing(t, out, "shell")
		if !requirementLine(out, "OK billing/shell") || !requirementLine(out, "OK orders/shell") {
			t.Errorf("the services must stay OK:\n%s", out)
		}
		ends(t, code, out, 0, "PASS")
	})
	t.Run("a service without task files has no shell requirement", func(t *testing.T) {
		dir := monorepoTooled(t, []string{"billing", "orders"}, nil)
		mutate(t, dir, func(dir string) { withoutTaskFiles(t, dir, "orders") })

		code, out := tooling(t, dir)
		noMissing(t, out, "orders/shell")
		if !requirementLine(out, "OK orders/mise.toml") || !requirementLine(out, "OK billing/shell") {
			t.Errorf("the service must pass its other rows and the other service stay OK:\n%s", out)
		}
		ends(t, code, out, 0, "PASS")
	})
}

func TestAMonorepoBuiltFromTheTemplatesPassesTheAudit(t *testing.T) {
	dir := monorepoTooled(t, []string{"billing", "orders"}, nil)

	code, out := tooling(t, dir)

	if missingLine(out) {
		t.Errorf("a MISSING line is printed:\n%s", out)
	}
	for _, row := range []string{"check", "check tasks", "billing/check", "orders/check tasks"} {
		if requirementLine(out, "OK "+row) {
			t.Errorf("a levels row %q is judged in a monorepo:\n%s", row, out)
		}
	}
	ends(t, code, out, 0, "PASS")
}
