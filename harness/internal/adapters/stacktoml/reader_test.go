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

[tests.go.unit]
task = "test:go"
tool = "gotestsum"

[tests.docker.vuln]
task = "test:image"

[exceptions.go]
architecture = "why"

[exceptions.ci]
check = "included pipeline"

[exceptions.tests]
"test:go T2" = "needs a service"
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
		Tests: map[string]map[tooling.Need]tooling.Entry{
			"go":     {"unit": {Task: "test:go", Tool: "gotestsum"}},
			"docker": {"vuln": {Task: "test:image"}},
		},
		Exceptions: map[string]map[tooling.Need]string{"go": {"architecture": "why"}, "ci": {"check": "included pipeline"}, "tests": {"test:go T2": "needs a service"}},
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
		"unknown entry key":    "[tests.go.unit]\ntask = \"x\"\nrunner = \"y\"\n",
		"wrong type tools":     "[project]\ntools = \"go\"\n",
		"wrong type task":      "[tests.go.unit]\ntask = 3\n",
		"wrong type exception": "[exceptions.go]\narchitecture = 3\n",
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
	d, _, err := New().Read(write(t, "[project]\nlayout = \"single\"\n[tests.go.fuzz]\ntask = \"x\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := d.Tests["go"]["fuzz"]; !ok {
		t.Error("unknown need dropped before Validate could refuse it")
	}
}

func TestReaderOldFormatIsTranslated(t *testing.T) {
	head := "[project]\ntools = [\"docker\", \"go\", \"cobol\"]\nlayout = \"single\"\n"
	const want = "[tests.docker.vuln], [tests.docker.secrets], [tests.docker.acceptance], [tests.go.unit], [tests.go.architecture], [tests.go.acceptance], [tests.go.mutation]"
	for name, body := range map[string]string{
		"tests":      "[tests.unit]\ntask = \"x\"\n",
		"exceptions": "[exceptions]\narchitecture = \"why\"\n",
	} {
		_, _, err := New().Read(write(t, head+body))
		if err == nil || !strings.Contains(err.Error(), "write "+want) {
			t.Errorf("%s: err = %v, want the translation %q", name, err, want)
		}
	}
}

func TestReaderOldFormatWithLegacyKeysGivesBothTranslations(t *testing.T) {
	_, _, err := New().Read(write(t, "[project]\nlanguages = [\"go\"]\npackages = [\"docker\"]\n[tests.unit]\ntask = \"test:go\"\n"))
	if err == nil {
		t.Fatal("err = nil")
	}
	for _, want := range []string{`write tools = ["go", "docker"] and [tests.go.`, "[tests.docker."} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want %q", err, want)
		}
	}
}

func TestReaderOldFormatWithToolsKeepsOnlyTables(t *testing.T) {
	_, _, err := New().Read(write(t, "[project]\ntools = [\"go\"]\nlanguages = [\"docker\"]\n[tests.unit]\ntask = \"x\"\n"))
	if err == nil || strings.Contains(err.Error(), "tools = [") || strings.Contains(err.Error(), "[tests.docker.") {
		t.Errorf("err = %v, want tables of go only", err)
	}
}

func TestReaderOldFormatWithOneLegacyKeyGivesTheToolsLine(t *testing.T) {
	for key, want := range map[string]string{"languages": `tools = ["go"]`, "packages": `tools = ["docker"]`} {
		tool := map[string]string{"languages": "go", "packages": "docker"}[key]
		_, _, err := New().Read(write(t, "[project]\n"+key+" = [\""+tool+"\"]\n[tests.unit]\ntask = \"x\"\n"))
		if err == nil || !strings.Contains(err.Error(), "write "+want+" and [tests."+tool+".") {
			t.Errorf("%s: err = %v, want %q", key, err, want)
		}
	}
}

func TestReaderAcceptsRuleFiles(t *testing.T) {
	if _, _, err := New().Read(write(t, "[rules]\nfiles = [\"Makefile\"]\n")); err != nil {
		t.Error(err)
	}
}
