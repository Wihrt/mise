package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A repository whose tracked configuration loads an ignored .env, played by the real mise.
func envRepo(t *testing.T, dotenv string) (string, string) {
	t.Helper()
	if _, err := exec.LookPath("mise"); err != nil {
		t.Skip("mise is not installed")
	}
	repo, out := t.TempDir(), t.TempDir()
	for _, name := range []string{"CHECK_TASKS", "CHECK_ENV", "CHECK_DOWN", "CHECK_REPORT_DIR", "CHECK_BASE", "CHECK_LEVEL", "GITLAB_CI", "MISE_ENV", "MISE_TASK_SKIP"} {
		t.Setenv(name, "")
	}
	for _, name := range []string{"MISE_ENV", "MISE_TASK_SKIP"} {
		_ = os.Unsetenv(name)
	}
	t.Setenv("MISE_OFFLINE", "1")
	t.Setenv("MISE_TRUSTED_CONFIG_PATHS", repo)
	t.Setenv("MISE_CONFIG_DIR", t.TempDir())
	t.Setenv("GITHUB_ACTIONS", "true")
	t.Setenv("GITHUB_STEP_SUMMARY", filepath.Join(out, "step.md"))
	t.Setenv("CHECK_JUNIT", filepath.Join(out, "check.xml"))
	suite := `#!/usr/bin/env bash
#MISE description="t"
echo "the key is $API_KEY"
echo "<testsuite name=\"s\"><testcase classname=\"c\" name=\"t[$API_KEY]\"><failure message=\"got $API_KEY\">$API_KEY</failure></testcase><testcase classname=\"c\" name=\"Test_$API_KEY\"><skipped/></testcase></testsuite>" >"$CHECK_REPORT_DIR/test-a.xml"
exit 1
`
	for path, content := range map[string]string{
		"mise.toml":         "[env]\nCHECK_TASKS = \"test:a\"\n_.file = { path = \".env\", redact = true }\n\n[tasks.lint]\nrun = \"echo $API_KEY\"\n",
		".gitignore":        ".tdd/\n.env\n",
		"mise-tasks/test/a": suite,
	} {
		full := filepath.Join(repo, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o700); err != nil { //nolint:gosec // G306: a script
			t.Fatal(err)
		}
	}
	gitIn(t, repo, "init", "-q", "-b", "main")
	gitIn(t, repo, "add", "-A")
	gitIn(t, repo, "commit", "-q", "-m", "chore(x): base")
	if err := os.WriteFile(filepath.Join(repo, ".env"), []byte(dotenv), 0o600); err != nil {
		t.Fatal(err)
	}
	return repo, out
}

func TestRunCommandAdmitsAnIgnoredEnvFileAndShowsNoneOfIt(t *testing.T) {
	const secret = "s3cr3t-hidden-value"
	cases := map[string]struct {
		dotenv string
		code   int
		says   string
	}{
		"a secret":        {"API_KEY=" + secret + "\n", 1, "UNTRACKED ENV .env\n"},
		"a gate variable": {"API_KEY=" + secret + "\nCHECK_TASKS=" + secret + "\n", 2, ".env is not tracked by git and sets CHECK_TASKS"},
		"unreadable":      {"API_KEY=" + secret + "\nBROKEN " + secret + "\n", 2, "mise "},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			repo, out := envRepo(t, c.dotenv)
			var stdout, stderr strings.Builder
			code := run([]string{"run", "--base", "main", "--repo", repo}, &stdout, &stderr, os.Getenv)
			all := stdout.String() + stderr.String()
			if code != c.code || !strings.Contains(all, c.says) {
				t.Fatalf("exit %d, want %d and %q:\n%s", code, c.code, c.says, all)
			}
			// A second pass finds the .tdd folder of the first, which mise is asked about too.
			if again := run([]string{"run", "--base", "main", "--repo", repo}, &stdout, &stderr, os.Getenv); again != c.code {
				t.Errorf("second pass: exit %d:\n%s%s", again, stdout.String(), stderr.String())
			}
			all = stdout.String() + stderr.String()
			for _, file := range []string{filepath.Join(out, "step.md"), filepath.Join(out, "check.xml"), filepath.Join(repo, ".tdd/check-report/check.log")} {
				all += written(t, file)
			}
			if c.code == 1 && !strings.Contains(written(t, filepath.Join(out, "step.md")), "[redacted]") {
				t.Errorf("the summary quotes no failure:\n%s", all)
			}
			if strings.Contains(all, secret) {
				t.Errorf("the secret shows:\n%s", all)
			}
		})
	}
}
