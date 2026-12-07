package tooling

import (
	"strings"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain/catalog"
)

func TestMiseNameAfterBackendAndOwner(t *testing.T) {
	for in, want := range map[string]string{
		"github:go-gremlins/gremlins": "gremlins",
		"aqua:dadav/helm-schema":      "helm-schema",
		"trivy":                       "trivy",
		"dadav/helm-schema":           "helm-schema",
	} {
		if got := MiseName(in); got != want {
			t.Errorf("MiseName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPackageNameStopsAtTheVersion(t *testing.T) {
	for in, want := range map[string]string{
		"pytest": "pytest", "pytest>=8": "pytest", "a<1": "a", "a==1": "a", "a!=1": "a", "a~=1": "a",
		"a[x]": "a", "a; python_version>'3'": "a", "a @ https://x": "a", "a @https://x": "a", "a b": "a",
	} {
		if got := PackageName(in); got != want {
			t.Errorf("PackageName(%q) = %q, want %q", in, got, want)
		}
	}
}

var chart = catalog.Tool{ID: "helm", Requires: []catalog.Requirement{
	{Source: catalog.Mise, Name: "helm"},
	{Source: catalog.Pyproject, Name: "pytest"},
	{Source: catalog.Setup, Name: "helm-unittest", Install: "helm-unittest"},
}}

func TestDependenciesAllProvided(t *testing.T) {
	lines := Dependencies([]catalog.Tool{chart}, []Tool{{Name: "aqua:x/helm"}}, []string{"pytest>=8"}, []string{"a", "helm plugin install helm-unittest"}, nil)
	if len(lines) != 1 || lines[0].String() != "OK dependencies" {
		t.Errorf("lines = %v", lines)
	}
}

func TestMiseDependencyMissing(t *testing.T) {
	lines := Dependencies([]catalog.Tool{chart}, []Tool{{Name: "other"}}, []string{"pytest"}, []string{"helm-unittest"}, nil)
	if len(lines) != 1 || lines[0].String() != "MISSING dependency: helm (mise, for helm)" {
		t.Errorf("lines = %v", lines)
	}
}

func TestPyprojectDependencyMissing(t *testing.T) {
	lines := Dependencies([]catalog.Tool{chart}, []Tool{{Name: "helm"}}, []string{"pytest-gremlins"}, []string{"helm-unittest"}, nil)
	if len(lines) != 1 || lines[0].String() != "MISSING dependency: pytest (pyproject, for helm)" {
		t.Errorf("lines = %v", lines)
	}
}

func TestSetupDependencyMissing(t *testing.T) {
	lines := Dependencies([]catalog.Tool{chart}, []Tool{{Name: "helm"}}, []string{"pytest"}, []string{"echo"}, nil)
	if len(lines) != 1 || lines[0].String() != "MISSING dependency: helm-unittest (setup, for helm)" {
		t.Errorf("lines = %v", lines)
	}
}

func TestSetupDependencyInstalledByDependedTask(t *testing.T) {
	tasks := map[string]Task{
		"setup":   {Name: "setup", Depends: []string{"install"}, Body: "prek install"},
		"install": {Name: "install", Body: "helm plugin install helm-unittest"},
		"other":   {Name: "other", Body: "unrelated"},
	}
	scripts := SetupScripts(tasks)
	if !strings.Contains(strings.Join(scripts, "|"), "helm-unittest") || len(scripts) != 2 {
		t.Errorf("scripts = %q", scripts)
	}
}

func TestSetupNotReachedByCheck(t *testing.T) {
	tasks := map[string]Task{"setup": {Name: "setup"}, "check": {Name: "check"}}
	for name, tt := range map[string]struct {
		tasks   map[string]Task
		reached map[string]bool
		want    string
	}{
		"absent":    {map[string]Task{"check": {}}, map[string]bool{"check": true}, "MISSING setup: no task setup"},
		"unreached": {tasks, map[string]bool{"check": true}, "MISSING setup: check does not depend on setup"},
		"reached":   {tasks, map[string]bool{"check": true, "setup": true}, "OK setup"},
	} {
		if got := SetupReached(tt.tasks, tt.reached).String(); got != tt.want {
			t.Errorf("%s: %q, want %q", name, got, tt.want)
		}
	}
}

func TestDependenciesTrackedFile(t *testing.T) {
	lock := catalog.Tool{ID: "python", Requires: []catalog.Requirement{{Source: catalog.Tracked, Name: "uv.lock"}}}
	if lines := Dependencies([]catalog.Tool{lock}, nil, nil, nil, []string{"uv.lock"}); lines[0].String() != "OK dependencies" {
		t.Errorf("tracked lock: %v", lines)
	}
	lines := Dependencies([]catalog.Tool{lock}, nil, nil, nil, []string{"other"})
	if len(lines) != 1 || lines[0].Kind != Missing || !strings.Contains(lines[0].String(), "uv.lock") {
		t.Errorf("untracked lock: %v", lines)
	}
}

func TestMiseKeyIsExact(t *testing.T) {
	req := catalog.Tool{ID: "helm", Requires: []catalog.Requirement{{Source: catalog.MiseKey, Name: "github:Wihrt/mise"}}}
	if got := Dependencies([]catalog.Tool{req}, []Tool{{Name: "aqua:someone/mise"}}, nil, nil, nil); len(got) != 1 || got[0].String() == "OK dependencies" {
		t.Errorf("another mise tool provides the key: %v", got)
	}
	if got := Dependencies([]catalog.Tool{req}, []Tool{{Name: "github:Wihrt/mise"}}, nil, nil, nil); len(got) != 1 || got[0].String() != "OK dependencies" {
		t.Errorf("declared key does not provide it: %v", got)
	}
}
