package acceptance

import (
	"path/filepath"
	"strings"
	"testing"
)

const gremlinsDecl = "\"github:go-gremlins/gremlins\" = \"0.5.0\"\n"

// [CAT-016]
func TestCAT016_AMonorepoServiceWithoutItsDependenciesFails(t *testing.T) {
	dir := monorepoTooled(t, []string{"billing"}, nil)
	mutate(t, dir, func(dir string) {
		edit(t, dir, "billing/mise.toml", gremlinsDecl, "")
	})

	code, out := tooling(t, dir)
	ends(t, code, out, 1, "FAIL")
	if !hasLine(out, "MISSING", "gremlins", "go") {
		t.Errorf("no MISSING line names gremlins and go:\n%s", out)
	}

	mutate(t, dir, func(dir string) {
		editMise(t, dir, "shfmt = \"3.14.1\"\n", "shfmt = \"3.14.1\"\n"+gremlinsDecl)
	})
	_, out = tooling(t, dir)
	if hasLine(out, "MISSING", "gremlins", "go") {
		t.Errorf("gremlins declared at the root, yet a MISSING line names it:\n%s", out)
	}
}

// [CAT-017]
func TestCAT017_PssSaysPassWhenEveryObjectIsAdmitted(t *testing.T) {
	code, out := pss(t, pssOK)
	ends(t, code, out, 0, "PASS")
}

// [CAT-018]
func TestCAT018_AnUntrackedUvLockFailsTheAudit(t *testing.T) {
	dir := tooledRepo(t, "none")
	withStack(t, dir, "tools = []", "tools = [\"python\"]")
	withMiseTools(t, dir, "uv = \"0.9.0\"\nruff = \"0.14.0\"\nty = \"0.0.1\"\n")
	mutate(t, dir, func(dir string) {
		write(t, dir+"/pyproject.toml", "[project]\nname = \"x\"\nversion = \"0.1.0\"\n\n[dependency-groups]\ndev = [\"pytest\", \"pytest-gremlins\"]\n")
		write(t, dir+"/src/x/__init__.py", "")
		write(t, dir+"/mise-tasks/setup", "#!/usr/bin/env bash\n#MISE description=\"Install the environment\"\nuv sync --frozen\n")
	})
	write(t, dir+"/uv.lock", "version = 1\n")

	code, out := tooling(t, dir)
	ends(t, code, out, 1, "FAIL")
	if !hasLine(out, "MISSING", "uv.lock") {
		t.Errorf("no MISSING line names uv.lock:\n%s", out)
	}
}

// [CAT-019]
func TestCAT019_AMonorepoRootIgnoresTheToolsOfItsServices(t *testing.T) {
	dir := monorepoTooled(t, []string{"billing"}, nil)
	mutate(t, dir, func(dir string) {
		run1(t, dir, "git", "rm", "-rq", "billing")
		for name, content := range tooledFiles(t, "chart") {
			name = strings.Replace(name, "chart/Chart.yaml", "charts/x/Chart.yaml", 1)
			write(t, filepath.Join(dir, "billing", name), content)
		}
		regenDocs(t, filepath.Join(dir, "billing"))
	})

	_, out := tooling(t, dir)
	if !exists(filepath.Join(dir, "billing", "charts", "x", "Chart.yaml")) {
		t.Fatalf("the service holds no chart")
	}
	for _, l := range lines(out) {
		if strings.HasPrefix(l, "MISSING") && strings.Contains(strings.ToLower(l), "helm") && !strings.Contains(l, "billing") {
			t.Errorf("MISSING line asks for helm at the root: %s", l)
		}
	}
}
