package mise

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestGoEnvAddsCount1(t *testing.T) {
	tests := []struct {
		name string
		in   []string
		want string
	}{
		{"unset", []string{"A=1"}, "GOFLAGS=-count=1"},
		{"other flag", []string{"GOFLAGS=-mod=mod"}, "GOFLAGS=-mod=mod -count=1"},
		{"already there", []string{"GOFLAGS=-count=1 -mod=mod"}, "GOFLAGS=-count=1 -mod=mod"},
	}
	for _, tt := range tests {
		got := goEnv(tt.in)
		if got[len(got)-1] != tt.want {
			t.Errorf("%s: %v, want last %q", tt.name, got, tt.want)
		}
		if tt.name == "unset" && !slices.Contains(got, "A=1") {
			t.Errorf("unset: other variables are kept, got %v", got)
		}
	}
}

// fakeMise puts a `mise` script that runs body first in the PATH.
func scriptMise(t *testing.T, body string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "mise"), []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil { //nolint:gosec // a test script
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

func TestStreamCopiesTheOutputAndReturnsTheExitCode(t *testing.T) {
	scriptMise(t, `echo "args: $*"; echo "base=$CHECK_BASE" >&2; pwd; exit 3`)
	dir := t.TempDir()
	var out bytes.Buffer
	code := (&Runner{environ: []string{"CHECK_BASE=main"}}).Stream(dir, "check", []string{"-v"}, &out)
	real, _ := filepath.EvalSymlinks(dir)
	want := "args: run check -v\nbase=main\n" + real + "\n"
	if code != 3 || out.String() != want {
		t.Errorf("exit %d, output %q, want %q", code, out.String(), want)
	}
}

func TestStreamSucceeds(t *testing.T) {
	scriptMise(t, "exit 0")
	if code := (&Runner{}).Stream(t.TempDir(), "check", nil, io.Discard); code != 0 {
		t.Errorf("exit %d", code)
	}
}

func TestStreamWithoutMise(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if code := (&Runner{}).Stream(t.TempDir(), "check", nil, io.Discard); code != 127 {
		t.Errorf("exit %d, want 127", code)
	}
}

func TestStreamMiseThatCannotRun(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "mise"), []byte("#!/nonexistent\n"), 0o700); err != nil { //nolint:gosec // a test script
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	if code := (&Runner{}).Stream(t.TempDir(), "check", nil, io.Discard); code != 127 {
		t.Errorf("exit %d, want 127", code)
	}
}

func TestRunWithAddsVariablesToTheEnvironmentOfTheTask(t *testing.T) {
	scriptMise(t, `echo "args: $*"; echo "report=$CHECK_REPORT_DIR base=$CHECK_BASE"`)
	res, err := (&Runner{environ: []string{"CHECK_BASE=main"}}).RunWith(t.TempDir(), "test:a", []string{"CHECK_REPORT_DIR=/x"}, 5)
	if err != nil || res.Code != 0 || res.Output != "args: run test:a\nreport=/x base=main\n" {
		t.Errorf("result %+v, err %v", res, err)
	}
}

func TestExecRunsMiseRunAndReturnsItsExitCode(t *testing.T) {
	scriptMise(t, `echo "args: $*"; echo "base=$CHECK_BASE" >&2; exit 3`)
	var out bytes.Buffer
	code, err := (&Runner{environ: []string{"CHECK_BASE=main"}}).Exec(context.Background(), t.TempDir(), []string{"--force", "lint"}, &out)
	if code != 3 || err != nil || out.String() != "args: run --force lint\nbase=main\n" {
		t.Errorf("exit %d, %v, output %q", code, err, out.String())
	}
}

func TestExecWaitsNoLongerThanTheDrainDelayForAProcessLeftBehind(t *testing.T) {
	previous := drainDelay
	t.Cleanup(func() { drainDelay = previous })
	drainDelay = 100 * time.Millisecond
	scriptMise(t, `/bin/sleep 5 & echo done`)
	var out bytes.Buffer
	start := time.Now()
	code, err := (&Runner{}).Exec(context.Background(), t.TempDir(), nil, &out)
	if code != 0 || err != nil || time.Since(start) > 3*time.Second {
		t.Errorf("exit %d, %v after %s", code, err, time.Since(start))
	}
}

func TestExecKillsTheTasksWhenTheContextEnds(t *testing.T) {
	scriptMise(t, `/bin/sleep 5; echo done`)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	var out bytes.Buffer
	start := time.Now()
	code, err := (&Runner{}).Exec(ctx, t.TempDir(), nil, &out)
	if code == 0 && err == nil || time.Since(start) > 3*time.Second || out.String() != "" {
		t.Errorf("exit %d, %v after %s, %q", code, err, time.Since(start), out.String())
	}
}

func TestExecWithoutAMiseThatRuns(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, err := (&Runner{}).Exec(context.Background(), t.TempDir(), nil, io.Discard); err == nil {
		t.Error("no mise is an error")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "mise"), []byte("#!/nonexistent\n"), 0o700); err != nil { //nolint:gosec // a test script
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	if _, err := (&Runner{}).Exec(context.Background(), t.TempDir(), nil, io.Discard); err == nil {
		t.Error("a mise that cannot start is an error")
	}
}

func TestEnvReadsWhatMiseResolves(t *testing.T) {
	scriptMise(t, `echo "{\"CHECK_TASKS\":\"$*\"}"`)
	env, err := NewReader().Env(context.Background(), t.TempDir())
	if err != nil || env["CHECK_TASKS"] != "env --json" {
		t.Errorf("%v, %v", env, err)
	}
	for _, body := range []string{"exit 1", "echo nope"} {
		scriptMise(t, body)
		if _, err := NewReader().Env(context.Background(), t.TempDir()); err == nil {
			t.Errorf("%q: no error", body)
		}
	}
}

func TestNewRunnerDropsTheVariablesThatSkipATask(t *testing.T) {
	t.Setenv("MISE_TASK_SKIP", "lint")
	t.Setenv("MISE_TASK_SKIP_DEPENDS", "1")
	t.Setenv("MISE_TASK_SKIPPED_NOT", "kept")
	environ := NewRunner().environ
	if slices.Contains(environ, "MISE_TASK_SKIP=lint") || slices.Contains(environ, "MISE_TASK_SKIP_DEPENDS=1") || !slices.Contains(environ, "MISE_TASK_SKIPPED_NOT=kept") {
		t.Errorf("%v", environ)
	}
}

func TestConfigsAndTaskFilesAreWhatMiseLoads(t *testing.T) {
	scriptMise(t, `case "$1 $2 $3 $4" in
"config ls --json ") echo '[{"path":"/r/mise.toml"},{"path":"/r/.env"}]' ;;
"tasks ls --json --hidden") echo '[{"source":"/r/mise.toml","file":null},{"source":"/r/mise-tasks/a","file":"/r/mise-tasks/a"},{"source":"/r/t.toml","file":"inc/y.sh"}]' ;;
*) exit 1 ;;
esac`)
	configs, err := NewReader().Configs(context.Background(), t.TempDir(), nil)
	if err != nil || !slices.Equal(configs, []string{"/r/mise.toml", "/r/.env"}) {
		t.Errorf("%v, %v", configs, err)
	}
	files, err := NewReader().TaskFiles(context.Background(), t.TempDir())
	if want := []string{"/r/mise.toml", "/r/mise-tasks/a", "/r/mise-tasks/a", "/r/t.toml", "inc/y.sh"}; err != nil || !slices.Equal(files, want) {
		t.Errorf("%v, %v", files, err)
	}
	for _, body := range []string{"exit 1", "echo nope"} {
		scriptMise(t, body)
		if _, err := NewReader().Configs(context.Background(), t.TempDir(), nil); err == nil {
			t.Errorf("configs %q: no error", body)
		}
		if _, err := NewReader().TaskFiles(context.Background(), t.TempDir()); err == nil {
			t.Errorf("tasks %q: no error", body)
		}
	}
}

func TestConfigsIgnoresTheFilesItIsToldToIgnore(t *testing.T) {
	scriptMise(t, `echo "[{\"path\":\"$MISE_IGNORED_CONFIG_PATHS\"}]"`)
	cases := map[string]struct {
		environ []string
		ignored []string
		want    string
	}{
		"nothing":               {nil, nil, ""},
		"the caller's alone":    {[]string{"MISE_IGNORED_CONFIG_PATHS=/c"}, nil, "/c"},
		"added":                 {nil, []string{"/a", "/b"}, "/a:/b"},
		"added to the caller's": {[]string{"MISE_IGNORED_CONFIG_PATHS=/c"}, []string{"/a"}, "/c:/a"},
	}
	for name, c := range cases {
		r := NewReader()
		r.environ = append(slices.DeleteFunc(r.environ, func(kv string) bool { return strings.HasPrefix(kv, "MISE_IGNORED_CONFIG_PATHS=") }), c.environ...)
		got, err := r.Configs(context.Background(), t.TempDir(), c.ignored)
		if err != nil || !slices.Equal(got, []string{c.want}) {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
	if _, err := NewReader().Configs(context.Background(), t.TempDir(), []string{"/a:b/mise.toml"}); err == nil {
		t.Error("a path holding ':' cannot be ignored, and was")
	}
}

func TestEnvSourcesAndRedactedValues(t *testing.T) {
	scriptMise(t, `case "$*" in
"env --json-extended") echo '{"Z":{"value":"1","source":"/r/.env"},"A":{"value":"2","source":"/r/.env"},"PATH":{"value":"/bin"},"C":{"value":"3","source":"node"}}' ;;
"env --json-extended --redacted") echo '{"S":{"value":"s3cret","source":"/r/.env"},"T":{"value":"other"}}' ;;
*) exit 1 ;;
esac`)
	sources, err := NewReader().EnvSources(context.Background(), t.TempDir())
	if err != nil || len(sources) != 1 || !slices.Equal(sources["/r/.env"], []string{"A", "Z"}) {
		t.Errorf("%v, %v", sources, err)
	}
	values, err := NewReader().Redacted(context.Background(), t.TempDir())
	slices.Sort(values)
	if err != nil || !slices.Equal(values, []string{"other", "s3cret"}) {
		t.Errorf("%v, %v", values, err)
	}
	scriptMise(t, "exit 1")
	if _, err := NewReader().EnvSources(context.Background(), t.TempDir()); err == nil {
		t.Error("sources: no error")
	}
	if _, err := NewReader().Redacted(context.Background(), t.TempDir()); err == nil {
		t.Error("redacted: no error")
	}
}

// mise quotes the lines of an env file it cannot read: its message must not be repeated.
func TestAFailedReadRepeatsNothingMiseSaid(t *testing.T) {
	scriptMise(t, `echo "2 | SECRET=hidden-value" >&2; exit 1`)
	dir := t.TempDir()
	_, errEnv := NewReader().Env(context.Background(), dir)
	_, errConfigs := NewReader().Configs(context.Background(), dir, nil)
	_, errTasks := NewReader().TaskFiles(context.Background(), dir)
	_, errSources := NewReader().EnvSources(context.Background(), dir)
	for _, err := range []error{errEnv, errConfigs, errTasks, errSources} {
		if err == nil || strings.Contains(err.Error(), "hidden-value") || !strings.Contains(err.Error(), "mise ") || !strings.Contains(err.Error(), dir) {
			t.Errorf("%v", err)
		}
	}
}
