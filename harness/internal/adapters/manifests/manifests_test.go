package manifests

import (
	"slices"
	"testing"
)

func TestMiseTools(t *testing.T) {
	names, err := New().MiseTools("[tools]\ngo = \"1\"\n\"github:o/gremlins\" = \"0.5\"\n\n[tasks.x]\nrun = \"y\"\n")
	slices.Sort(names)
	if err != nil || !slices.Equal(names, []string{"github:o/gremlins", "go"}) {
		t.Errorf("MiseTools = %v, %v", names, err)
	}
	if _, err := New().MiseTools("[tools"); err == nil {
		t.Error("a broken file is an error")
	}
}

func TestGroupPackages(t *testing.T) {
	pkgs, err := New().GroupPackages("[project]\nname = \"x\"\n\n[dependency-groups]\ndev = [\"pytest>=8\", {include-group = \"lint\"}]\nlint = [\"ruff\"]\n")
	slices.Sort(pkgs)
	if err != nil || !slices.Equal(pkgs, []string{"pytest>=8", "ruff"}) {
		t.Errorf("GroupPackages = %v, %v", pkgs, err)
	}
	if _, err := New().GroupPackages("[dependency-groups"); err == nil {
		t.Error("a broken file is an error")
	}
}

func TestCICommands(t *testing.T) {
	github := "name: ci\non: [push]\njobs:\n  a:\n    steps:\n      - uses: actions/checkout@v4\n      - run: mise run check\n      - run: |\n          echo a\n          mise run lint\n"
	got, err := New().CICommands(".github/workflows/ci.yml", github)
	if err != nil || !slices.Equal(got, []string{"", "mise run check", "echo a\nmise run lint\n"}) {
		t.Errorf("github CICommands = %q, %v", got, err)
	}
	gitlab := "stages: [a]\nvariables:\n  X: y\ninclude:\n  - local: a.yml\nlint:\n  script: mise run lint\ncheck:\n  script:\n    - mise setup\n    - mise run check\n    - 3\nnoscript:\n  stage: a\n"
	got, err = New().CICommands(".gitlab-ci.yml", gitlab)
	slices.Sort(got)
	if err != nil || !slices.Equal(got, []string{"mise run check", "mise run lint", "mise setup"}) {
		t.Errorf("gitlab CICommands = %q, %v", got, err)
	}
	for _, file := range []string{".github/workflows/ci.yml", ".gitlab-ci.yml"} {
		if _, err := New().CICommands(file, "a: [b"); err == nil {
			t.Errorf("a broken %s is an error", file)
		}
	}
}
