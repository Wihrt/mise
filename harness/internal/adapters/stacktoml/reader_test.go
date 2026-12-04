package stacktoml

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain/tooling"
)

const full = `[project]
tools = ["go", "docker"]
layout = "monorepo"
exposes = ["api"]

[legacy]
tasks = ["Makefile: build"]

[tests.unit]
task = "test:go"
tool = "gotestsum"

[exceptions]
architecture = "why"
`

func write(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "stack.toml"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestReadFull(t *testing.T) {
	d, found, err := New().Read(write(t, full))
	if err != nil || !found {
		t.Fatalf("found=%v err=%v", found, err)
	}
	want := tooling.Declaration{
		Tools: []string{"go", "docker"}, Layout: "monorepo", Exposes: []string{"api"},
		LegacyTasks: []string{"Makefile: build"},
		Tests:       map[tooling.Need]tooling.Entry{"unit": {Task: "test:go", Tool: "gotestsum"}},
		Exceptions:  map[tooling.Need]string{"architecture": "why"},
	}
	if !reflect.DeepEqual(d, want) {
		t.Errorf("got %+v, want %+v", d, want)
	}
}

func TestReadAbsent(t *testing.T) {
	_, found, err := New().Read(t.TempDir())
	if found || err != nil {
		t.Errorf("found=%v err=%v, want false, nil", found, err)
	}
}

func TestReadUnreadable(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "stack.toml"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, _, err := New().Read(dir); err == nil {
		t.Error("a directory named stack.toml must be an error")
	}
}

func TestReadErrors(t *testing.T) {
	tests := map[string]string{
		"invalid toml":         "[project\n",
		"unknown project key":  "[project]\nlangs = []\n",
		"unknown top table":    "[extra]\na = 1\n",
		"unknown entry key":    "[tests.unit]\ntask = \"x\"\nrunner = \"y\"\n",
		"wrong type tools":     "[project]\ntools = \"go\"\n",
		"wrong type task":      "[tests.unit]\ntask = 3\n",
		"wrong type exception": "[exceptions]\narchitecture = 3\n",
		"unknown legacy key":   "[legacy]\nfoo = []\n",
	}
	for name, content := range tests {
		t.Run(name, func(t *testing.T) {
			if _, _, err := New().Read(write(t, content)); err == nil {
				t.Error("want an error")
			}
		})
	}
}

func TestReaderLegacyKeysTranslated(t *testing.T) {
	_, _, err := New().Read(write(t, "[project]\nlanguages = [\"go\"]\nlayout = \"single\"\npackages = [\"docker\"]\n"))
	if err == nil || !strings.Contains(err.Error(), `tools = ["go", "docker"]`) {
		t.Errorf("err = %v, want the translation", err)
	}
}

func TestReaderEmptyLegacyKeyIsError(t *testing.T) {
	for key, want := range map[string]string{"languages": `tools = []`, "packages": `tools = []`} {
		_, _, err := New().Read(write(t, "[project]\n"+key+" = []\n"))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s = []: err = %v, want %q", key, err, want)
		}
	}
}

func TestReadKeepsUnknownNeedForValidation(t *testing.T) {
	d, _, err := New().Read(write(t, "[project]\nlayout = \"single\"\n[tests.fuzz]\ntask = \"x\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := d.Tests["fuzz"]; !ok {
		t.Error("unknown need dropped before Validate could refuse it")
	}
}
