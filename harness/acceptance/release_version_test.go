package acceptance

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// cogBump builds a throwaway git repository carrying the cog.toml of this repository, with
// "feat: a" tagged v0.1.0 followed by the given commit, runs `cog bump --auto --dry-run` in it
// and returns the standard output, the standard error and the exit code.
func cogBump(t *testing.T, next string) (string, string, int) {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := os.ReadFile(filepath.Join(root, "cog.toml")) //nolint:gosec // G304: path built from the repository root
	if err != nil {
		t.Fatal(err)
	}
	which := exec.CommandContext(context.Background(), "mise", "which", "cog")
	which.Dir = root
	bin, err := which.Output()
	if err != nil {
		t.Fatalf("mise which cog: %v", err)
	}
	cog := strings.TrimSpace(string(bin))

	dir := t.TempDir()
	//nolint:gosec // G703: dir is t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "cog.toml"), cfg, 0o600); err != nil {
		t.Fatal(err)
	}
	env := []string{}
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, "GIT_") {
			env = append(env, e)
		}
	}
	run := func(name string, args ...string) (string, string, int) {
		cmd := exec.CommandContext(context.Background(), name, args...) //nolint:gosec // G204: fixed test commands
		cmd.Dir = dir
		cmd.Env = env
		var so, se bytes.Buffer
		cmd.Stdout, cmd.Stderr = &so, &se
		code := 0
		if err := cmd.Run(); err != nil {
			var ee *exec.ExitError
			if !errors.As(err, &ee) {
				t.Fatalf("%s: %v", name, err)
			}
			code = ee.ExitCode()
		}
		return so.String(), se.String(), code
	}
	git := func(args ...string) {
		t.Helper()
		if _, se, code := run("git", args...); code != 0 {
			t.Fatalf("git %v: %s", args, se)
		}
	}
	git("init", "-q")
	git("config", "user.name", "Test")
	git("config", "user.email", "test@example.com")
	git("config", "commit.gpgsign", "false")
	git("add", "cog.toml")
	git("commit", "-q", "-m", "feat: a")
	git("tag", "v0.1.0")
	git("commit", "-q", "--allow-empty", "-m", next)
	return run(cog, "bump", "--auto", "--dry-run")
}

func TestREL007_CogRecognisesLastReleaseTag(t *testing.T) {
	out, se, code := cogBump(t, "fix: c")
	if code != 0 {
		t.Fatalf("exit code %d, stderr: %s", code, se)
	}
	if got := strings.TrimSpace(out); got != "v0.1.1" {
		t.Fatalf("stdout = %q, want v0.1.1", out)
	}
}

func TestREL008_NoVersionWithoutBumpingCommit(t *testing.T) {
	out, se, code := cogBump(t, "docs: b")
	if code != 0 {
		t.Fatalf("exit code %d, stderr: %s", code, se)
	}
	re := regexp.MustCompile(`^v\d+\.\d+\.\d+$`)
	for _, l := range strings.Split(out, "\n") {
		if re.MatchString(strings.TrimSpace(l)) {
			t.Fatalf("stdout has a version line %q:\n%s", l, out)
		}
	}
}
