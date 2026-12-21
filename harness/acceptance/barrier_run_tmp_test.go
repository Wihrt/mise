package acceptance

import (
	"path/filepath"
	"testing"
)

// [OCB-021]
func TestOCB021_TemporaryFolderExistsAndAcceptsWrites(t *testing.T) {
	_, main, _, policy, env := barrierFixture(t)

	script := filepath.Join(main, "tmp.sh")
	write(t, script, "f=$(mktemp) && echo tmpdir=\"$TMPDIR\" && echo file=\"$f\"\n")

	// the caller sets no temporary folder
	code, out, errOut := runBoth(t, main, env, "env", "-u", "TMPDIR", "-u", "CLAUDE_CODE_TMPDIR", "-u", "CLAUDE_TMPDIR",
		harness, "barrier", "run", "--agent", "opencode", "--policy", policy, "--", "/bin/sh", script)
	if code != 0 {
		t.Fatalf("barrier run exit %d, want 0:\n%s\n%s", code, out, errOut)
	}
	tmpdir, file := fieldOf(out, "tmpdir="), fieldOf(out, "file=")
	if tmpdir == "" || file == "" || filepath.Dir(file) != filepath.Clean(tmpdir) {
		t.Errorf("mktemp file %q is not inside TMPDIR %q of the barrier:\n%s", file, tmpdir, out)
	}
}
