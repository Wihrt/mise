package acceptance

import (
	"path/filepath"
	"testing"
)

const sbxNoMount = 97 // exit code of the script when the mount cannot be set up

// sbxDecoyScript creates the decoys in the repository ($1), mounts /dev/null
// over them, optionally adds a real untracked file ($3 = note), then runs the
// harness binary ($2).
const sbxDecoyScript = `
set -e
repo=$1; bin=$2; mode=$3
mkdir -p "$repo/.claude"
: > "$repo/.mcp.json"
: > "$repo/.claude/settings.json"
mount --bind /dev/null "$repo/.mcp.json" || exit 97
mount --bind /dev/null "$repo/.claude/settings.json" || exit 97
if [ "$mode" = note ]; then echo x > "$repo/note.txt"; fi
set +e
exec "$bin" local dirty --repo "$repo"
`

func sbxDirty(t *testing.T, mode string) (int, string) {
	t.Helper()
	r := newRepo(t)
	r.commit(files{"suivi.txt": "un\n"}, "init")
	if code, out := run(t, r.dir, nil, "unshare", "-rm", "true"); code != 0 {
		t.Skipf("no unprivileged mount namespace here: unshare -rm exit %d %s", code, out)
	}
	script := filepath.Join(r.parent, "decoys.sh")
	write(t, script, sbxDecoyScript)
	code, out, errOut := runBoth(t, r.dir, nil, "unshare", "-rm", "sh", script, r.dir, harness, mode)
	if code == sbxNoMount {
		t.Skipf("cannot bind-mount /dev/null in a user namespace: %s", errOut)
	}
	return code, out
}

// [SBX-008]
func TestSBX008_DecoysDoNotMakeADirtyTree(t *testing.T) {
	t.Run("decoys only", func(t *testing.T) {
		code, out := sbxDirty(t, "none")
		if code != 0 || out != "" {
			t.Fatalf("exit %d, stdout %q; want 0 and empty", code, out)
		}
	})
	t.Run("with a real untracked file", func(t *testing.T) {
		code, out := sbxDirty(t, "note")
		if code != 1 {
			t.Fatalf("exit %d, want 1:\n%s", code, out)
		}
		with(t, out, "note.txt")
		without(t, out, ".mcp.json", ".claude/settings.json")
	})
}

// [SBX-009]
func TestSBX009_AModifiedTreeStaysRefused(t *testing.T) {
	t.Run("modified tracked file", func(t *testing.T) {
		r := newRepo(t)
		r.commit(files{"suivi.txt": "un\n"}, "init")
		r.write("suivi.txt", "deux\n")
		code, out := run(t, r.dir, nil, harness, "local", "dirty", "--repo", r.dir)
		if code != 1 {
			t.Fatalf("exit %d, want 1:\n%s", code, out)
		}
		with(t, out, "suivi.txt")
	})
	t.Run("not a git repository", func(t *testing.T) {
		dir := t.TempDir()
		code, out := run(t, dir, nil, harness, "local", "dirty", "--repo", dir)
		if code != 2 {
			t.Fatalf("exit %d, want 2:\n%s", code, out)
		}
	})
}

// [SBX-012]
func TestSBX012_AFailingGitStatusIsNeverACleanTree(t *testing.T) {
	r := newRepo(t)
	r.commit(files{"suivi.txt": "un\n"}, "init")
	r.write("suivi.txt", "deux\n")
	r.write(".git/index", "pas un index\n")
	code, out := run(t, r.dir, nil, harness, "local", "dirty", "--repo", r.dir)
	if code != 2 {
		t.Fatalf("exit %d, want 2:\n%s", code, out)
	}
}
