package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The suites of the templates give their JUnit to the pass, named after their task, whether they pass or not.
func TestSuiteTemplatesHandTheirJUnitToThePass(t *testing.T) {
	stub := "#!/bin/sh\nfor a; do case $a in --junitxml=*) echo junit >\"${a#*=}\";; .tdd/*.xml) echo junit >\"$a\";; esac; done\nexit ${STATUS:-0}\n"
	for path, report := range map[string]string{
		"go/mise-tasks/test/go": "test-go.xml", "py/mise-tasks/test/py": "test-py.xml",
		"go/container/mise-tasks/test/container": "test-container.xml", "py/container/mise-tasks/test/container": "test-container.xml",
	} {
		script, err := filepath.Abs(templates + path)
		if err != nil {
			t.Fatal(err)
		}
		bin := t.TempDir()
		for tool, body := range map[string]string{"gotestsum": stub, "uv": stub, "go": "#!/bin/sh\n"} {
			if err := os.WriteFile(filepath.Join(bin, tool), []byte(body), 0o700); err != nil { //nolint:gosec // G306: a script
				t.Fatal(err)
			}
		}
		for _, status := range []string{"0", "1", "unset"} {
			repo, reports := t.TempDir(), t.TempDir()
			env := []string{"PATH=" + bin + ":" + os.Getenv("PATH")}
			want := "junit\n"
			if status == "unset" {
				status, want = "0", ""
			} else {
				env = append(env, "CHECK_REPORT_DIR="+reports)
			}
			if err := os.Mkdir(filepath.Join(repo, ".tdd"), 0o700); err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(t.Context(), "bash", script) //nolint:gosec // G204: a template of this repository
			cmd.Dir, cmd.Env = repo, append(env, "STATUS="+status)
			out, err := cmd.CombinedOutput()
			if (err == nil) != (status == "0") {
				t.Errorf("%s status %s: %v\n%s", path, status, err, out)
			}
			if got := written(t, filepath.Join(reports, report)); got != want {
				t.Errorf("%s status %s: report %q, want %q", path, status, got, want)
			}
		}
	}
}
