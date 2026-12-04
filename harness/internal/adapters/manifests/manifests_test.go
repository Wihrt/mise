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
