package mise

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Wihrt/mise/harness/internal/domain/tooling"
)

func TestDecodeTools(t *testing.T) {
	const data = "{\n" +
		"  \"node\": [{\"version\": \"24.22.2\", \"requested_version\": \"24\", \"installed\": true, \"source\": {\"path\": \"/repo/mise.toml\"}}],\n" +
		"  \"jq\":   [{\"version\": \"1.8.2\", \"requested_version\": \"1.8.2\", \"installed\": false, \"source\": {\"path\": \"/repo/.config/mise.toml\"}}],\n" +
		"  \"global\": [{\"version\": \"1\", \"requested_version\": \"latest\", \"installed\": true, \"source\": {\"path\": \"/root/.config/mise/config.toml\"}}],\n" +
		"  \"template\": [{\"version\": \"1\", \"requested_version\": \"latest\", \"installed\": true, \"source\": {\"path\": \"/repo/config.toml\"}}],\n" +
		"  \"dropin\": [{\"version\": \"1\", \"requested_version\": \"latest\", \"installed\": true, \"source\": {\"path\": \"/repo/conf.d/harness.toml\"}}],\n" +
		"  \"nested\": [{\"version\": \"3\", \"requested_version\": \"3\", \"installed\": true, \"source\": {\"path\": \"/repo/mise/config.toml\"}}],\n" +
		"  \"sibling\": [{\"version\": \"1\", \"requested_version\": \"1\", \"installed\": true, \"source\": {\"path\": \"/repo-other/mise.toml\"}}],\n" +
		"  \"linked\": [{\"version\": \"2\", \"requested_version\": \"2\", \"installed\": true, \"source\": {\"path\": \"/real/repo/mise.toml\"}}]\n" +
		"}"
	got, err := DecodeTools([]byte(data), []string{"/repo", "/real/repo"})
	if err != nil {
		t.Fatal(err)
	}
	want := []tooling.Tool{
		{Name: "jq", Requested: "1.8.2", Resolved: "1.8.2", Installed: false, Source: ".config/mise.toml"},
		{Name: "linked", Requested: "2", Resolved: "2", Installed: true, Source: "mise.toml"},
		{Name: "nested", Requested: "3", Resolved: "3", Installed: true, Source: "mise/config.toml"},
		{Name: "node", Requested: "24", Resolved: "24.22.2", Installed: true, Source: "mise.toml"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("tools = %+v, want %+v", got, want)
	}
	if _, err := DecodeTools([]byte("["), nil); err == nil {
		t.Error("invalid JSON: want an error")
	}
}

func TestDecodeTasks(t *testing.T) {
	const data = "[\n" +
		"{\"name\": \"//orders:check\", \"description\": \"gate\", \"source\": \"/repo/orders/mise.toml\", \"depends\": [\"lint:*\", \"//orders:lint\"], \"depends_post\": [\"down\"],\n" +
		"\"run\": [{\"tasks\": [\"lint\", \"//orders:test\"]}, {\"task\": \"mutation\"}, \"bash scripts/all.sh\", {\"task\": \"\", \"tasks\": null}]},\n" +
		"{\"name\": \"mine\", \"global\": true, \"source\": \"/repo/orders/mise.toml\", \"run\": []},\n" +
		"{\"name\": \"//:root-task\", \"source\": \"/repo/mise.toml\", \"run\": []},\n" +
		"{\"name\": \"parent-tasks-file\", \"source\": \"/repo/mise-tasks/x\", \"run\": []},\n" +
		"{\"name\": \"parent-dot-config\", \"source\": \"/repo/.config/mise.toml\", \"run\": []},\n" +
		"{\"name\": \"shared\", \"description\": \"s\", \"source\": \"/repo/orders/../shared/t.toml\", \"run\": []},\n" +
		"{\"name\": \"plain\", \"description\": \"d\", \"source\": \"/repo/orders/inc.toml\", \"usage\": \" \", \"sources\": [\"/repo/orders/src/**\"], \"run\": [\"true\"]},\n" +
		"{\"name\": \"spec\", \"source\": \"/repo/orders/mise.toml\", \"usage\": \"arg \\\"<x>\\\"\", \"run\": []},\n" +
		"{\"name\": \"script\", \"source\": \"/repo/orders/mise-tasks/script\", \"file\": \"/repo/orders/mise-tasks/script\", \"run\": []}\n" +
		"]"
	got, err := decodeTasks([]byte(data), []string{"/repo/orders"})
	if err != nil {
		t.Fatal(err)
	}
	want := []listedTask{
		{Task: tooling.Task{Name: "check", Description: "gate", Depends: []string{"lint:*", "lint"}, DependsPost: []string{"down"}, Runs: []string{"lint", "test", "mutation"}, Commands: true, Source: "mise.toml"}, Raw: "//orders:check"},
		{Task: tooling.Task{Name: "shared", Description: "s"}, Raw: "shared"},
		{Task: tooling.Task{Name: "plain", Description: "d", Commands: true, Sources: []string{"/repo/orders/src/**"}, Source: "inc.toml"}, Raw: "plain", Usage: " "},
		{Task: tooling.Task{Name: "spec", Source: "mise.toml"}, Raw: "spec", Usage: "arg \"<x>\""},
		{Task: tooling.Task{Name: "script", File: "mise-tasks/script", Source: "mise-tasks/script"}, Raw: "script", Script: "/repo/orders/mise-tasks/script"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("tasks = %+v, want %+v", got, want)
	}
	for _, bad := range []string{`{`, `[{"name": "x", "run": [3]}]`} {
		if _, err := decodeTasks([]byte(bad), nil); err == nil {
			t.Errorf("%s: want an error", bad)
		}
	}
}

func TestDecodeCheckTasks(t *testing.T) {
	const own = `"source": "/repo/.config/mise.toml"`
	tests := []struct {
		name   string
		in     string
		want   []string
		source string
	}{
		{"blanks separate the names", `{"CHECK_TASKS": {"value": " a  b\tc ", ` + own + `}}`, []string{"a", "b", "c"}, ".config/mise.toml"},
		{"set outside the folder", `{"CHECK_TASKS": {"value": "a", "source": "/home/me/.config/mise/config.toml"}}`, []string{"a"}, ""},
		{"no file behind it", `{"CHECK_TASKS": {"value": "a", "source": ""}}`, []string{"a"}, ""},
		{"unset", `{"OTHER": {"value": "x", ` + own + `}}`, []string{}, ""},
		{"empty", `{"CHECK_TASKS": {"value": "", ` + own + `}}`, []string{}, ".config/mise.toml"},
	}
	for _, tt := range tests {
		got, source, err := decodeCheckTasks([]byte(tt.in), []string{"/repo"})
		if err != nil || !reflect.DeepEqual(got, tt.want) || source != tt.source {
			t.Errorf("%s: got %v, %q, %v; want %v, %q", tt.name, got, source, err, tt.want, tt.source)
		}
	}
	if _, _, err := decodeCheckTasks([]byte(`[`), nil); err == nil {
		t.Error("want an error for a malformed document")
	}
}

func TestLocalName(t *testing.T) {
	for in, want := range map[string]string{
		"check": "check", "//:check": "check", "//orders:lint:go": "lint:go", "//a/b:x": "x", "x//y:z": "x//y:z",
	} {
		if got := localName(in); got != want {
			t.Errorf("localName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestOwnedBy(t *testing.T) {
	dirs := []string{"/repo/orders"}
	for source, want := range map[string]bool{
		"/repo/orders/mise.toml":               true,
		"/repo/orders/.config/mise.toml":       true,
		"/repo/orders/mise-tasks/a":            true,
		"/repo/orders/../shared/t.toml":        true,
		"/repo/shared/tasks.toml":              true,
		"/cache/git/abcd/base.toml":            true,
		"":                                     true,
		"/repo/mise.toml":                      false,
		"/repo/.config/mise/config.toml2":      true,
		"/repo/.mise.local.toml":               false,
		"/repo/mise/config.toml":               false,
		"/repo/.mise.toml":                     false,
		"/repo/mise.local.toml":                false,
		"/repo/.config/mise.toml":              false,
		"/repo/.config/mise/config.toml":       false,
		"/repo/mise-tasks/a":                   false,
		"/repo/.config/mise/tasks/a":           false,
		"/mise.toml":                           false,
		"/repo/tasks.toml":                     true,
		"/repo/a/b/mise.toml":                  true,
		"/repo/mise/nested/mise.toml":          true,
		"/repo/.config/other/mise.toml":        true,
		"/repo/mise.toml.bak":                  true,
		"/repo/mise-tasks":                     true,
		"/repo/notmise.toml":                   true,
		"/home/u/.config/mise/tasks/a":         true,
		"/repo/orders-old/mise.toml":           true,
		"/repo-other/mise.toml":                true,
		"/repo/orders2/mise-tasks/a":           true,
		"/repo/.mise/tasks/a":                  false,
		"/repo/mise/tasks/a":                   false,
		"/repo/.mise-tasks/a":                  false,
		"/repo/mise.toml/x":                    true,
		"/repo/mise..toml":                     true,
		"/repo/.config/mise/conf.d/extra.toml": true,
	} {
		if got := ownedBy(source, dirs); got != want {
			t.Errorf("ownedBy(%q) = %v, want %v", source, got, want)
		}
	}
	if ownedBy("/real/repo/mise.toml", []string{"/real/repo/orders", "/repo/orders"}) {
		t.Error("a parent configuration is found through any spelling of the folder")
	}
}

func TestDecodeParams(t *testing.T) {
	const data = "{\"usage_spec\": {\"cmd\": {\n" +
		"  \"args\":  [{\"name\": \"environment\", \"env\": \"TEST_ENV\"}, {\"name\": \"second\"}],\n" +
		"  \"flags\": [{\"name\": \"region\", \"env\": \"REGION\"}, {\"name\": \"dry\"}]}}}"
	got, err := DecodeParams([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	want := []tooling.Param{
		{Kind: "arg", Name: "environment", Env: "TEST_ENV"}, {Kind: "arg", Name: "second"},
		{Kind: "flag", Name: "region", Env: "REGION"}, {Kind: "flag", Name: "dry"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("params = %+v, want %+v", got, want)
	}
	if got, err := DecodeParams([]byte(`{"name": "x"}`)); err != nil || got != nil {
		t.Errorf("no usage spec: %v, %v", got, err)
	}
	if _, err := DecodeParams([]byte("[")); err == nil {
		t.Error("invalid JSON: want an error")
	}
}

func miseOnPath(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("mise"); err != nil {
		t.Skip("mise is not on PATH")
	}
}

func TestConfigReadsWhatMiseResolves(t *testing.T) {
	miseOnPath(t)
	dir := t.TempDir()
	write := func(rel, content string) {
		t.Helper()
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("mise.toml", `[tools]
fd = "9.9.9"

[task_config]
includes = ["tasks/included.toml", "mise-tasks"]

[tasks.check]
description = "gate"
depends = ["lint:*"]
depends_post = ["down"]
run = [{ tasks = ["test", "included"] }, { task = "plain" }, { task = "secret" }]

[tasks."lint:a"]
description = "a"
run = "true"

[tasks.test]
description = "t"
usage = '''
arg "[environment]" env="TEST_ENV"
flag "--region <region>"
'''
run = "true"

[tasks.down]
run = "true"

[tasks.secret]
hide = true
description = "a hidden task"
run = "true"

[tasks.plain]
description = "p"
sources = ["src/**"]
run = "bash scripts/all.sh"

[env]
CHECK_TASKS = "plain test"
`)
	write("tasks/included.toml", "[included]\ndescription = \"from an included file\"\nrun = \"true\"\n")
	write("mise-tasks/filetask", "#!/usr/bin/env bash\n#MISE description=\"f\"\n#USAGE arg \"<x>\" env=\"X\"\ntrue\n")
	if err := os.Chmod(filepath.Join(dir, "mise-tasks/filetask"), 0o700); err != nil { //nolint:gosec // G302: a task file must be executable
		t.Fatal(err)
	}

	// The audit never trusts a folder for the user: this one is trusted by the environment, as the user would.
	t.Setenv("MISE_TRUSTED_CONFIG_PATHS", dir)
	cfg, err := NewReader().Config(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cfg.Tools, []tooling.Tool{{Name: "fd", Requested: "9.9.9", Resolved: "9.9.9", Source: "mise.toml"}}) {
		t.Errorf("tools = %+v", cfg.Tools)
	}
	check := cfg.Tasks["check"]
	if !reflect.DeepEqual(check.Depends, []string{"lint:*"}) || !reflect.DeepEqual(check.DependsPost, []string{"down"}) ||
		!reflect.DeepEqual(check.Runs, []string{"test", "included", "plain", "secret"}) {
		t.Errorf("check = %+v", check)
	}
	if got := cfg.Tasks["included"].Description; got != "from an included file" {
		t.Errorf("a task of an included file is lost: %+v", cfg.Tasks["included"])
	}
	if got := cfg.Tasks["secret"]; got.Description != "a hidden task" {
		t.Errorf("a hidden task of the chain is lost: %+v", got)
	}
	wantParams := []tooling.Param{{Kind: "arg", Name: "environment", Env: "TEST_ENV"}, {Kind: "flag", Name: "region"}}
	if got := cfg.Tasks["test"].Params; !reflect.DeepEqual(got, wantParams) {
		t.Errorf("test params = %+v", got)
	}
	if got := cfg.Tasks["filetask"].Params; !reflect.DeepEqual(got, []tooling.Param{{Kind: "arg", Name: "x", Env: "X"}}) {
		t.Errorf("a #USAGE line of a file task is lost: %+v", cfg.Tasks["filetask"])
	}
	if got := cfg.Tasks["plain"].Sources; len(got) != 1 || !strings.HasSuffix(got[0], "src/**") {
		t.Errorf("plain sources = %v", got)
	}
	if got := cfg.Tasks["test"].Sources; len(got) != 0 {
		t.Errorf("a task without sources has %v", got)
	}
	if cfg.CheckTasksSource != "mise.toml" {
		t.Errorf("CheckTasksSource = %q", cfg.CheckTasksSource)
	}
	if want := []string{"plain", "test"}; !reflect.DeepEqual(cfg.CheckTasks, want) {
		t.Errorf("CheckTasks = %v, want %v", cfg.CheckTasks, want)
	}
	if !strings.Contains(cfg.Docs, "## `check`") {
		t.Errorf("docs = %q", cfg.Docs)
	}
}

func TestConfigErrors(t *testing.T) {
	t.Run("mise absent", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		_, err := NewReader().Config(context.Background(), t.TempDir())
		if err == nil || !strings.Contains(err.Error(), "mise not found") {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("mise cannot resolve the configuration", func(t *testing.T) {
		miseOnPath(t)
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "mise.toml"), []byte("[tasks.x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := NewReader().Config(context.Background(), dir)
		if err == nil || !strings.Contains(err.Error(), "mise ") {
			t.Errorf("err = %v", err)
		}
	})
}

func TestConfigAcceptsAFolderGivenThroughASymbolicLink(t *testing.T) {
	miseOnPath(t)
	real := t.TempDir()
	if err := os.WriteFile(filepath.Join(real, "mise.toml"), []byte("[tools]\nfd = \"9.9.9\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	cfg, err := NewReader().Config(context.Background(), link)
	if err != nil || len(cfg.Tools) != 1 {
		t.Errorf("tools = %+v, %v", cfg.Tools, err)
	}
}

func TestConfigLeavesTheTasksOfAParentFolderOut(t *testing.T) {
	miseOnPath(t)
	parent := t.TempDir()
	child := filepath.Join(parent, "child")
	if err := os.Mkdir(child, 0o750); err != nil {
		t.Fatal(err)
	}
	for dir, task := range map[string]string{parent: "parent-task", child: "own-task"} {
		toml := "[tasks." + task + "]\ndescription = \"d\"\nrun = \"true\"\n"
		if err := os.WriteFile(filepath.Join(dir, "mise.toml"), []byte(toml), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("MISE_CEILING_PATHS", "")
	cfg, err := NewReader().Config(context.Background(), child)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cfg.Tasks["own-task"]; !ok || len(cfg.Tasks) != 1 {
		t.Errorf("tasks = %+v, want only own-task", cfg.Tasks)
	}
}

// fakeMise puts a `mise` on PATH that records the `tasks info` calls it receives.
func fakeMise(t *testing.T, tasksJSON string) (dir, log string) {
	t.Helper()
	bin := t.TempDir()
	dir, log = t.TempDir(), filepath.Join(t.TempDir(), "calls")
	script := "#!/bin/sh\n" +
		"case \"$1 $2\" in\n" +
		"\"ls --current\") echo '{}' ;;\n" +
		"\"tasks ls\") cat <<EOF\n" + strings.ReplaceAll(tasksJSON, "SRC", "$PWD/mise.toml") + "\nEOF\n;;\n" +
		"\"tasks info\") echo \"$3\" >> \"$MISE_CALLS\"; echo '{}' ;;\n" +
		"\"env --json-extended\") echo '{\"CHECK_TASKS\": {\"value\": \"a  b c\", \"source\": \"'\"$PWD\"'/mise.toml\"}}' ;;\n" +
		"esac\n"
	if err := os.WriteFile(filepath.Join(bin, "mise"), []byte(script), 0o700); err != nil { //nolint:gosec // G306: the fake must be executable
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("MISE_CALLS", log)
	return dir, log
}

func TestConfigAsksForTheUsageOnlyOfTheTasksThatHaveOne(t *testing.T) {
	tasks := `[{"name":"plain","source":"SRC","usage":"","file":null,"run":[]},` +
		`{"name":"blank","source":"SRC","usage":"  ","file":null,"run":[]},` +
		`{"name":"spec","source":"SRC","usage":"arg \"<x>\"","file":null,"run":[]},` +
		`{"name":"script","source":"SRC","usage":"","file":"/x/script","run":[]}]`
	dir, log := fakeMise(t, tasks)
	cfg, err := NewReader().Config(context.Background(), dir)
	if err != nil || len(cfg.Tasks) != 4 {
		t.Fatalf("Config = %+v, %v", cfg, err)
	}
	if want := []string{"a", "b", "c"}; !reflect.DeepEqual(cfg.CheckTasks, want) {
		t.Errorf("CheckTasks = %v, want %v", cfg.CheckTasks, want)
	}
	data, _ := os.ReadFile(log) //nolint:gosec // G304: the test's own file
	asked := strings.Fields(string(data))
	slices.Sort(asked)
	if !reflect.DeepEqual(asked, []string{"script", "spec"}) {
		t.Errorf("tasks info was called for %v, want only spec and script", asked)
	}
}

func TestConfigWithoutAnyUsageMakesNoInfoCall(t *testing.T) {
	dir, log := fakeMise(t, `[{"name":"plain","source":"SRC","usage":"","file":null,"run":[]}]`)
	if _, err := NewReader().Config(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(log); err == nil {
		t.Error("tasks info was called although no task has a usage or a file")
	}
}

func TestConfigReportsAFailingInfoCall(t *testing.T) {
	bin := t.TempDir()
	script := "#!/bin/sh\n" +
		"case \"$1 $2\" in\n" +
		"\"ls --current\") echo '{}' ;;\n" +
		"\"tasks ls\") echo \"[{\\\"name\\\":\\\"spec\\\",\\\"source\\\":\\\"$PWD/mise.toml\\\",\\\"usage\\\":\\\"arg\\\",\\\"run\\\":[]}]\" ;;\n" +
		"\"tasks info\") echo boom >&2; exit 3 ;;\n" +
		"esac\n"
	if err := os.WriteFile(filepath.Join(bin, "mise"), []byte(script), 0o700); err != nil { //nolint:gosec // G306: the fake must be executable
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	_, err := NewReader().Config(context.Background(), t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "tasks info spec") || !strings.Contains(err.Error(), "boom") {
		t.Errorf("err = %v", err)
	}
}

func TestConfigNeverLiftsTheTrustCheck(t *testing.T) {
	bin := t.TempDir()
	log := filepath.Join(t.TempDir(), "env")
	script := "#!/bin/sh\n" +
		"env | grep '^MISE_' >> \"$MISE_ENV_LOG\"\n" +
		"echo 'mise ERROR Config files in x/mise.toml are not trusted.' >&2\n" +
		"exit 1\n"
	if err := os.WriteFile(filepath.Join(bin, "mise"), []byte(script), 0o700); err != nil { //nolint:gosec // G306: the fake must be executable
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("MISE_ENV_LOG", log)
	t.Setenv("MISE_YES", "1")
	t.Setenv("MISE_TRUSTED_CONFIG_PATHS", "/users/own/choice")
	dir := t.TempDir()
	_, err := NewReader().Config(context.Background(), dir)
	want := "mise does not trust x/mise.toml: read its configuration, then run mise trust"
	if err == nil || err.Error() != want {
		t.Errorf("err = %v, want %q", err, want)
	}
	data, _ := os.ReadFile(log) //nolint:gosec // G304: the test's own file
	if strings.Contains(string(data), "MISE_YES") {
		t.Errorf("MISE_YES reached mise:\n%s", data)
	}
	if !strings.Contains(string(data), "MISE_TRUSTED_CONFIG_PATHS=/users/own/choice") {
		t.Errorf("the user's MISE_TRUSTED_CONFIG_PATHS was dropped:\n%s", data)
	}
}

func TestUntrusted(t *testing.T) {
	tests := []struct{ stderr, want string }{
		{"mise ERROR Config files in /a/b/mise.toml are not trusted.\nTrust them", "/a/b/mise.toml"},
		{"mise ERROR Config files in /p/mise.toml, /p/.mise.toml are not trusted.", "/p/mise.toml, /p/.mise.toml"},
		{"x\nmise ERROR error parsing config file: /a/mise.toml\nmise ERROR Config files in /parent/mise.toml are not trusted.", "/parent/mise.toml"},
		{"mise ERROR something is not trusted", "/folder"},
		{"", "/folder"},
	}
	for _, tt := range tests {
		if got := untrusted(tt.stderr, "/folder"); got != tt.want {
			t.Errorf("untrusted(%q) = %q, want %q", tt.stderr, got, tt.want)
		}
	}
}

func TestReaderBounds(t *testing.T) {
	r := NewReader()
	if r.timeout != 2*time.Minute || r.waitDelay != 2*time.Second {
		t.Errorf("timeout = %v, waitDelay = %v", r.timeout, r.waitDelay)
	}
}

func TestWithoutYes(t *testing.T) {
	got := withoutYes([]string{"A=1", "MISE_YES=1", "MISE_YES_NOT=2", "B=MISE_YES=3"})
	if !reflect.DeepEqual(got, []string{"A=1", "MISE_YES_NOT=2", "B=MISE_YES=3"}) {
		t.Errorf("withoutYes = %v", got)
	}
}

func TestRelativeFile(t *testing.T) {
	in, out := "/repo/orders/mise-tasks/a/b", "/elsewhere/t"
	tests := []struct {
		name string
		file *string
		want string
	}{
		{"none", nil, ""},
		{"under the folder", &in, "mise-tasks/a/b"},
		{"outside", &out, ""},
	}
	for _, tt := range tests {
		if got := relativeFile(tt.file, []string{"/other", "/repo/orders"}); got != tt.want {
			t.Errorf("%s: relativeFile = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestNeedsInfo(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	withUsage := write("with", "#!/usr/bin/env bash\n#MISE description=\"d\"\n#USAGE arg \"<x>\" env=\"X\"\ntrue\n")
	without := write("without", "#!/usr/bin/env bash\n#MISE description=\"d\"\ntrue\n")
	tests := []struct {
		name string
		l    listedTask
		want bool
	}{
		{"a usage of a configuration file", listedTask{Usage: "arg \"<x>\""}, true},
		{"a blank usage", listedTask{Usage: " \n"}, false},
		{"nothing", listedTask{}, false},
		{"a task file with a USAGE line", listedTask{Script: withUsage}, true},
		{"a task file without", listedTask{Script: without}, false},
		{"a task file that cannot be read is asked about", listedTask{Script: filepath.Join(dir, "gone")}, true},
		{"a usage and a task file without", listedTask{Usage: "flag \"--a\"", Script: without}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.l.needsInfo(); got != tt.want {
				t.Errorf("needsInfo = %v, want %v", got, tt.want)
			}
		})
	}
	if scriptPath(nil) != "" || scriptPath(&withUsage) != withUsage {
		t.Error("scriptPath")
	}
}

func TestTheBoundKillsMiseAndItsChildren(t *testing.T) {
	bin, pidFile := t.TempDir(), filepath.Join(t.TempDir(), "child.pid")
	// A mise that starts a child without exec, as a template calling exec() or git does, and waits for it.
	script := "#!/bin/sh\nsleep 30 &\necho $! > \"$CHILD_PID\"\nwait\n"
	if err := os.WriteFile(filepath.Join(bin, "mise"), []byte(script), 0o700); err != nil { //nolint:gosec // G306: the fake must be executable
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("CHILD_PID", pidFile)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	start := time.Now()
	_, err := NewReader().Config(ctx, t.TempDir())
	if err == nil {
		t.Fatal("a mise that never ends must be an error")
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("Config returned after %v, the bound was 1s: the child was waited for", elapsed)
	}
	data, rerr := os.ReadFile(pidFile) //nolint:gosec // G304: the test's own file
	if rerr != nil {
		t.Fatal(rerr)
	}
	pid, perr := strconv.Atoi(strings.TrimSpace(string(data)))
	if perr != nil {
		t.Fatal(perr)
	}
	deadline := time.Now().Add(3 * time.Second)
	for syscall.Kill(pid, 0) == nil && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if syscall.Kill(pid, 0) == nil {
		_ = syscall.Kill(pid, syscall.SIGKILL)
		t.Errorf("the child %d of mise is still running: an orphan", pid)
	}
}

func TestRelativeFileOfAConfigurationFile(t *testing.T) {
	rel, abs := "scripts/x.sh", "/repo/orders/scripts/y.sh"
	if got := relativeFile(&rel, []string{"/repo/orders"}); got != "scripts/x.sh" {
		t.Errorf("relative file = %q", got)
	}
	if got := relativeFile(&abs, []string{"/repo/orders"}); got != "scripts/y.sh" {
		t.Errorf("absolute file = %q", got)
	}
	dirty := "./scripts/../x.sh"
	if got := relativeFile(&dirty, []string{"/repo/orders"}); got != "x.sh" {
		t.Errorf("dirty file = %q", got)
	}
}

// isolateMise gives mise an empty state and a trust list the test controls, with no CI variable.
func isolateMise(t *testing.T, trusted string) {
	t.Helper()
	t.Setenv("MISE_STATE_DIR", t.TempDir())
	t.Setenv(trustedPaths, trusted)
	for _, name := range []string{"CI", "GITHUB_ACTIONS", "GITLAB_CI"} {
		t.Setenv(name, "")
		_ = os.Unsetenv(name)
	}
}

func trustedOf(r *Reader) (string, bool) {
	for _, kv := range r.environ {
		if v, ok := strings.CutPrefix(kv, trustedPaths+"="); ok {
			return v, true
		}
	}
	return "", false
}

func TestForSnapshotTrustsItOnlyWhereTheRootIsTrusted(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "mise.toml"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for name, tt := range map[string]struct {
		trusted string
		want    string
	}{"trusted root": {root, root + ":/snap"}, "untrusted root": {"", ""}} {
		t.Run(name, func(t *testing.T) {
			isolateMise(t, tt.trusted)
			base := NewReader()
			got, _ := trustedOf(base.ForSnapshot(root, "/snap"))
			if got != tt.want {
				t.Errorf("trusted paths %q, want %q", got, tt.want)
			}
			if os.Getenv(trustedPaths) != tt.trusted {
				t.Errorf("the process environment was changed to %q", os.Getenv(trustedPaths))
			}
			if v, _ := trustedOf(base); v != tt.trusted {
				t.Errorf("the base reader was changed to %q", v)
			}
		})
	}
}

func TestForSnapshotTrustsAnUnsetTrustList(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "mise.toml"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	isolateMise(t, "")
	_ = os.Unsetenv(trustedPaths)
	if out, err := exec.CommandContext(context.Background(), "mise", "trust", filepath.Join(root, "mise.toml")).CombinedOutput(); err != nil { //nolint:gosec // G204: fixed test arguments
		t.Fatalf("mise trust: %v\n%s", err, out)
	}
	got, ok := trustedOf(NewReader().ForSnapshot(root, "/snap"))
	if !ok || got != "/snap" {
		t.Errorf("trusted paths %q (set: %v), want /snap", got, ok)
	}
	if _, set := os.LookupEnv(trustedPaths); set {
		t.Error("the process environment was changed")
	}
}

func TestForSnapshotNeverLiftsTheTrustCheck(t *testing.T) {
	bin := t.TempDir()
	log := filepath.Join(t.TempDir(), "env")
	script := "#!/bin/sh\nenv | grep '^MISE_YES' >> \"$MISE_ENV_LOG\"\necho \"$@\" >> \"$MISE_ENV_LOG\"\necho 'x: trusted'\n"
	if err := os.WriteFile(filepath.Join(bin, "mise"), []byte(script), 0o700); err != nil { //nolint:gosec // G306: a fake mise must be executable
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("MISE_ENV_LOG", log)
	t.Setenv("MISE_YES", "1")
	t.Setenv(trustedPaths, "") // registers the restore of an inherited value
	_ = os.Unsetenv(trustedPaths)
	got, _ := trustedOf(NewReader().ForSnapshot(t.TempDir(), "/snap"))
	if got != "/snap" {
		t.Errorf("trusted paths %q, want /snap", got)
	}
	data, err := os.ReadFile(log) //nolint:gosec // G304: a path the test made
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(data)) != "trust --show" {
		t.Errorf("mise saw:\n%s\nwant only `trust --show` with no MISE_YES", data)
	}
}
