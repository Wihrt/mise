package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const templates = "../../../claude/skills/repo-tooling/templates/"

// toolbox is a PATH without qg: the few real tools the templates use, and stubs for the mutation tools. SURVIVOR makes
// jq find a surviving mutant.
func toolbox(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	for _, name := range []string{"bash", "git", "paste", "mkdir", "cat", "env"} {
		real, err := exec.LookPath(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(real, filepath.Join(bin, name)); err != nil {
			t.Fatal(err)
		}
	}
	// The mutation tools run the tests of the repository: they must not get what names the verdict of the suite or
	// writes for the pass.
	const unspoken = `[ -z "${CHECK_REPORT_DIR:-}${MISE_TASK_NAME:-}${CHECK_JUNIT:-}${GITHUB_STEP_SUMMARY:-}" ]`
	stubs := map[string]string{"uv": unspoken, "helm-mutation-test": unspoken, "jq": `[ -z "${SURVIVOR:-}" ]`}
	for name, body := range stubs {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil { //nolint:gosec // G306: a script
			t.Fatal(err)
		}
	}
	return bin
}

func TestMutationTemplatesWriteTheirVerdictWithoutQg(t *testing.T) {
	cases := map[string]struct {
		env      []string
		previous string
		ok       bool
		verdict  string
	}{
		"mutants killed":    {env: []string{"MUTATION_FULL=1"}, ok: true, verdict: "PASS\n"},
		"nothing to mutate": {env: []string{"CHECK_BASE=HEAD"}, ok: true, verdict: "PASS\n"},
		"a survivor":        {env: []string{"MUTATION_FULL=1", "SURVIVOR=1"}},
		"after a FAIL":      {env: []string{"MUTATION_FULL=1"}, previous: "FAIL\n", ok: true, verdict: "FAIL\n"},
		"outside a pass":    {env: []string{"MUTATION_FULL=1", "CHECK_REPORT_DIR=", "MISE_TASK_NAME="}, ok: true},
		"without a task":    {env: []string{"CHECK_BASE=HEAD", "MISE_TASK_NAME="}, ok: true},
	}
	for path, task := range map[string]string{"py/mise-tasks/mutation/py": "mutation:py", "helm/mise-tasks/mutation/helm/<chart>": "mutation:helm:demo"} {
		script, err := os.ReadFile(templates + path) //nolint:gosec // G304: a template of this repository
		if err != nil {
			t.Fatal(err)
		}
		filled := strings.NewReplacer("<chart-dir>", "charts/demo", "<chart>", "demo", "<paquet>", "src").Replace(string(script))
		for name, c := range cases {
			t.Run(task+" "+name, func(t *testing.T) {
				repo, reports := t.TempDir(), filepath.Join(t.TempDir(), "reports")
				for _, file := range []string{"task", "src/a.py", "charts/demo/Chart.yaml"} {
					full := filepath.Join(repo, file)
					if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(full, []byte(filled), 0o600); err != nil { //nolint:gosec // G703: files of the test's own folder
						t.Fatal(err)
					}
				}
				gitIn(t, repo, "init", "-q", "-b", "main")
				gitIn(t, repo, "add", "-A")
				gitIn(t, repo, "commit", "-q", "-m", "chore(x): base")
				verdict := filepath.Join(reports, strings.ReplaceAll(task, ":", "-")+".verdict")
				if c.previous != "" {
					if err := os.MkdirAll(reports, 0o700); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(verdict, []byte(c.previous), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				bin := toolbox(t)
				cmd := exec.CommandContext(t.Context(), filepath.Join(bin, "bash"), "task") //nolint:gosec // G204: the template
				cmd.Dir = repo
				cmd.Env = append([]string{"PATH=" + bin, "HOME=" + repo, "CHECK_REPORT_DIR=" + reports, "MISE_TASK_NAME=" + task, "CHECK_JUNIT=j.xml", "GITHUB_STEP_SUMMARY=s.md"}, c.env...)
				out, err := cmd.CombinedOutput()
				if (err == nil) != c.ok {
					t.Errorf("%v:\n%s", err, out)
				}
				if got := written(t, verdict); got != c.verdict {
					t.Errorf("verdict %q, want %q:\n%s", got, c.verdict, out)
				}
			})
		}
	}
}

// The jq of a template passes a report only when each mutant was seen by a test or could not be tried: an error, or a
// status the template does not know, is no success.
func TestMutationTemplatesRefuseAnUnknownFate(t *testing.T) {
	cases := map[string]map[string]bool{
		"py/mise-tasks/mutation/py": {
			`{"summary":{"total":3,"zapped":2,"survived":0,"timeout":1,"error":0,"percentage":100}}`:   true,
			`{"summary":{"total":3,"zapped":2,"survived":1,"timeout":0,"error":0,"percentage":66}}`:    false,
			`{"summary":{"total":3,"zapped":2,"survived":0,"timeout":0,"error":1,"percentage":66}}`:    false,
			`{"summary":{"total":3,"zapped":2,"survived":0,"timeout":0,"pardoned":1,"percentage":66}}`: false,
			`{}`: false,
			`{"summary":{"total":3,"zapped":3,"survived":0,"timeout":0},"skipped_files":{"src/broken.py":"syntax"}}`: false,
			`{"summary":{"total":3,"zapped":3,"survived":0,"timeout":0},"skipped_files":{}}`:                         true,
		},
		"helm/mise-tasks/mutation/helm/<chart>": {
			`{"tally":{"killed":2,"timeout":1,"invalid":1,"equivalent":1,"survived":0,"noCoverage":0,"error":0}}`: true,
			`{"tally":{"killed":2,"survived":1,"noCoverage":0}}`:                                                  false,
			`{"tally":{"killed":2,"survived":0,"noCoverage":1}}`:                                                  false,
			`{"tally":{"killed":2,"survived":0,"noCoverage":0,"error":1}}`:                                        false,
			`{"tally":{"killed":2,"survived":0,"noCoverage":0,"flaky":1}}`:                                        false,
			`{}`: false,
		},
	}
	jq := regexp.MustCompile(`(?m)^jq -e '([^']+)'`)
	for path, reports := range cases {
		script, err := os.ReadFile(templates + path) //nolint:gosec // G304: a template of this repository
		if err != nil {
			t.Fatal(err)
		}
		found := jq.FindStringSubmatch(string(script))
		if found == nil {
			t.Fatalf("%s: no jq verdict", path)
		}
		for report, pass := range reports {
			cmd := exec.CommandContext(t.Context(), "jq", "-e", found[1]) //nolint:gosec // G204: the filter of the template
			cmd.Stdin = strings.NewReader(report)
			if out, err := cmd.CombinedOutput(); (err == nil) != pass {
				t.Errorf("%s %s: %v %s", path, report, err, out)
			}
		}
	}
}
