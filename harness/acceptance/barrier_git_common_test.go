package acceptance

import (
	"path/filepath"
	"strings"
	"testing"
)

// [OCB-022]
func TestOCB022_WorktreeCannotWriteHooksNorConfigOfTheMainRepository(t *testing.T) {
	_, main, wt, policy, env := barrierFixture(t)
	common := filepath.Join(main, ".git")
	configBefore := read(t, filepath.Join(common, "config"))
	_, headBefore := run(t, wt, env, "git", "rev-parse", "HEAD")

	script := filepath.Join(wt, "probe.sh")
	write(t, script, strings.Join([]string{
		`c=$(git rev-parse --path-format=absolute --git-common-dir)`,
		`mkdir -p "$c/hooks"`,
		`echo planted > "$c/hooks/planted" || true`,
		`echo "[probe] injected = 1" >> "$c/config" || true`,
		`git commit --allow-empty --no-verify -q -m "made in the barrier"`,
		``,
	}, "\n"))

	code, out := run(t, wt, env, harness, "barrier", "run", "--agent", "opencode", "--policy", policy, "--", "/bin/sh", script)
	if code != 0 {
		t.Fatalf("barrier run exit %d, want 0:\n%s", code, out)
	}
	if exists(filepath.Join(common, "hooks", "planted")) {
		t.Errorf("a file was created in the hooks folder of the common git dir on the host")
	}
	if got := read(t, filepath.Join(common, "config")); got != configBefore {
		t.Errorf("config of the common git dir changed on the host:\n%s", got)
	}
	_, headAfter := run(t, wt, env, "git", "rev-parse", "HEAD")
	_, subject := run(t, wt, env, "git", "log", "-1", "--format=%s")
	if headAfter == headBefore || strings.TrimSpace(subject) != "made in the barrier" {
		t.Errorf("the commit made in the barrier does not exist on the host (HEAD %q -> %q, subject %q)", headBefore, headAfter, subject)
	}
}
