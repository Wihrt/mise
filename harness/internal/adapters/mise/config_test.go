package mise

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain/tooling"
)

func TestDecodeTools(t *testing.T) {
	const data = "{\n" +
		"  \"node\": [{\"version\": \"24.22.2\", \"requested_version\": \"24\", \"installed\": true, \"source\": {\"path\": \"/repo/mise.toml\"}}],\n" +
		"  \"jq\":   [{\"version\": \"1.8.2\", \"requested_version\": \"1.8.2\", \"installed\": false, \"source\": {\"path\": \"/repo/.config/mise.toml\"}}],\n" +
		"  \"global\": [{\"version\": \"1\", \"requested_version\": \"latest\", \"installed\": true, \"source\": {\"path\": \"/root/.config/mise/config.toml\"}}],\n" +
		"  \"sibling\": [{\"version\": \"1\", \"requested_version\": \"1\", \"installed\": true, \"source\": {\"path\": \"/repo-other/mise.toml\"}}],\n" +
		"  \"linked\": [{\"version\": \"2\", \"requested_version\": \"2\", \"installed\": true, \"source\": {\"path\": \"/real/repo/mise.toml\"}}]\n" +
		"}"
	got, err := DecodeTools([]byte(data), []string{"/repo", "/real/repo"})
	if err != nil {
		t.Fatal(err)
	}
	want := []tooling.Tool{
		{Name: "jq", Requested: "1.8.2", Resolved: "1.8.2", Installed: false},
		{Name: "linked", Requested: "2", Resolved: "2", Installed: true},
		{Name: "node", Requested: "24", Resolved: "24.22.2", Installed: true},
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
		"  {\"name\": \"check\", \"description\": \"gate\", \"global\": false, \"depends\": [\"lint:*\"], \"depends_post\": [\"down\"],\n" +
		"   \"run\": [{\"tasks\": [\"lint\", \"test\"]}, {\"task\": \"mutation\"}, \"bash scripts/all.sh\", {\"task\": \"\", \"tasks\": null}]},\n" +
		"  {\"name\": \"mine\", \"description\": \"\", \"global\": true, \"run\": []},\n" +
		"  {\"name\": \"plain\", \"description\": \"d\", \"run\": [\"true\"]}\n" +
		"]"
	got, err := DecodeTasks([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	want := []tooling.Task{
		{Name: "check", Description: "gate", Depends: []string{"lint:*"}, DependsPost: []string{"down"}, Runs: []string{"lint", "test", "mutation"}},
		{Name: "plain", Description: "d"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("tasks = %+v, want %+v", got, want)
	}
	for _, bad := range []string{`{`, `[{"name": "x", "run": [3]}]`} {
		if _, err := DecodeTasks([]byte(bad)); err == nil {
			t.Errorf("%s: want an error", bad)
		}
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
run = [{ tasks = ["test", "included"] }, { task = "plain" }]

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

[tasks.plain]
description = "p"
run = "bash scripts/all.sh"
`)
	write("tasks/included.toml", "[included]\ndescription = \"from an included file\"\nrun = \"true\"\n")
	write("mise-tasks/filetask", "#!/usr/bin/env bash\n#MISE description=\"f\"\n#USAGE arg \"<x>\" env=\"X\"\ntrue\n")
	if err := os.Chmod(filepath.Join(dir, "mise-tasks/filetask"), 0o700); err != nil { //nolint:gosec // G302: a task file must be executable
		t.Fatal(err)
	}

	// An untrusted configuration must not make mise ask: the call trusts the folder itself.
	t.Setenv("MISE_TRUSTED_CONFIG_PATHS", "")
	cfg, err := NewReader().Config(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cfg.Tools, []tooling.Tool{{Name: "fd", Requested: "9.9.9", Resolved: "9.9.9"}}) {
		t.Errorf("tools = %+v", cfg.Tools)
	}
	check := cfg.Tasks["check"]
	if !reflect.DeepEqual(check.Depends, []string{"lint:*"}) || !reflect.DeepEqual(check.DependsPost, []string{"down"}) ||
		!reflect.DeepEqual(check.Runs, []string{"test", "included", "plain"}) {
		t.Errorf("check = %+v", check)
	}
	if got := cfg.Tasks["included"].Description; got != "from an included file" {
		t.Errorf("a task of an included file is lost: %+v", cfg.Tasks["included"])
	}
	wantParams := []tooling.Param{{Kind: "arg", Name: "environment", Env: "TEST_ENV"}, {Kind: "flag", Name: "region"}}
	if got := cfg.Tasks["test"].Params; !reflect.DeepEqual(got, wantParams) {
		t.Errorf("test params = %+v", got)
	}
	if got := cfg.Tasks["filetask"].Params; !reflect.DeepEqual(got, []tooling.Param{{Kind: "arg", Name: "x", Env: "X"}}) {
		t.Errorf("a #USAGE line of a file task is lost: %+v", cfg.Tasks["filetask"])
	}
	if !strings.Contains(cfg.Docs, "## `check`") {
		t.Errorf("docs = %q", cfg.Docs)
	}
}

func TestConfigErrors(t *testing.T) {
	t.Run("mise absent", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		_, err := NewReader().Config(t.TempDir())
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
		_, err := NewReader().Config(dir)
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
	cfg, err := NewReader().Config(link)
	if err != nil || len(cfg.Tools) != 1 {
		t.Errorf("tools = %+v, %v", cfg.Tools, err)
	}
}
