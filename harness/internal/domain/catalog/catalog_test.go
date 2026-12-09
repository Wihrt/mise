package catalog

import (
	"path"
	"reflect"
	"testing"
)

func has(files ...string) func(string) bool {
	return func(rel string) bool {
		for _, f := range files {
			if f == rel {
				return true
			}
		}
		return false
	}
}

func ids(ts []Tool) []string {
	var out []string
	for _, t := range ts {
		out = append(out, t.ID)
	}
	return out
}

func TestAllOrder(t *testing.T) {
	if got := ids(All()); !reflect.DeepEqual(got, []string{"go", "python", "docker", "helm"}) {
		t.Fatalf("got %v", got)
	}
}

func TestAllReturnsACopy(t *testing.T) {
	a := All()
	a[0].ID = "x"
	if All()[0].ID != "go" {
		t.Fatal("All shares its slice")
	}
}

func named(files ...string) func(string) bool {
	return func(name string) bool {
		for _, f := range files {
			if path.Base(f) == name {
				return true
			}
		}
		return false
	}
}

func TestLookup(t *testing.T) {
	tool, ok := Lookup("helm")
	if !ok || tool.ID != "helm" {
		t.Fatalf("got %v %v", tool, ok)
	}
	if _, ok := Lookup("nope"); ok {
		t.Fatal("unknown id found")
	}
}

func TestDetect(t *testing.T) {
	cases := []struct {
		name  string
		files []string
		want  []string
	}{
		{"go cmd", []string{"go.mod", "cmd"}, []string{"go"}},
		{"go internal", []string{"go.mod", "internal"}, []string{"go"}},
		{"go.mod alone", []string{"go.mod"}, nil},
		{"dirs alone", []string{"cmd", "internal"}, nil},
		{"python", []string{"pyproject.toml", "src"}, []string{"python"}},
		{"pyproject alone", []string{"pyproject.toml"}, nil},
		{"src alone", []string{"src"}, nil},
		{"docker", []string{"Dockerfile"}, []string{"docker"}},
		{"helm", []string{"Chart.yaml"}, []string{"helm"}},
		{"helm nested chart", []string{"charts/app/Chart.yaml"}, []string{"helm"}},
		{"not a chart", []string{"NotChart.yaml", "Chart.yaml.bak"}, nil},
		{"all", []string{"go.mod", "cmd", "pyproject.toml", "src", "Dockerfile", "Chart.yaml"}, []string{"go", "python", "docker", "helm"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := ids(Detected(Inputs{Has: has(c.files...), Named: named(c.files...)}))
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestDetectHelmNestedChart(t *testing.T) {
	in := Inputs{Has: has("deploy/Chart.yaml"), Named: named("deploy/Chart.yaml")}
	if got := ids(Detected(in)); !reflect.DeepEqual(got, []string{"helm"}) {
		t.Errorf("got %v", got)
	}
}

func TestEntries(t *testing.T) {
	want := map[string]struct {
		kind    Kind
		rule    string
		needs   []string
		skill   string
		diagram bool
		image   bool
		req     []Requirement
	}{
		"go": {Stack, "go.mod and cmd/ or internal/", []string{"unit", "architecture", "acceptance", "mutation"}, "stack-go-app", true, false,
			[]Requirement{{Mise, "go", ""}, {Mise, "gotestsum", ""}, {Mise, "golangci-lint", ""}, {Mise, "gremlins", ""}}},
		"python": {Stack, "pyproject.toml and src/", []string{"unit", "architecture", "acceptance", "mutation"}, "stack-py-app", true, false,
			[]Requirement{{Mise, "uv", ""}, {Mise, "ruff", ""}, {Mise, "ty", ""}, {Pyproject, "pytest", ""}, {Pyproject, "pytest-gremlins", ""}, {Tracked, "uv.lock", ""}, {Setup, "project packages", "uv sync"}}},
		"docker": {Transverse, "Dockerfile", []string{"vuln", "secrets", "acceptance"}, "docker-build-strategies", false, true,
			[]Requirement{{Mise, "hadolint", ""}, {Mise, "trivy", ""}}},
		"helm": {Transverse, "Chart.yaml", []string{"unit", "mutation", "architecture", "sast"}, "helm-chart-authoring", false, false,
			[]Requirement{{Mise, "helm", ""}, {Mise, "kubeconform", ""}, {Mise, "trivy", ""}, {Mise, "helm-mutation-test", ""}, {Mise, "helm-schema", ""}, {Mise, "helm-docs", ""}, {MiseKey, "github:Wihrt/mise", ""}, {Setup, "helm-unittest", "helm-unittest"}}},
	}
	for _, tool := range All() {
		w := want[tool.ID]
		if tool.Kind != w.kind || tool.Rule != w.rule || !reflect.DeepEqual(tool.Needs, w.needs) ||
			tool.Skill != w.skill || tool.Diagram != w.diagram || tool.Image != w.image ||
			!reflect.DeepEqual(tool.Requires, w.req) {
			t.Errorf("%s: got %+v", tool.ID, tool)
		}
	}
}

func TestInDirJoinsTheFolderForHasAndNamed(t *testing.T) {
	var gotRel, gotDir, gotName string
	in := InDir("svc", func(rel string) bool { gotRel = rel; return true },
		func(dir, name string) bool { gotDir, gotName = dir, name; return true })
	if !in.Has("go.mod") || !in.Named("x.py") {
		t.Fatal("Has and Named must answer from the given functions")
	}
	if gotRel != "svc/go.mod" || gotDir != "svc" || gotName != "x.py" {
		t.Errorf("got %q, %q, %q", gotRel, gotDir, gotName)
	}
}
