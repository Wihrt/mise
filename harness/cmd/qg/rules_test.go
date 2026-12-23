package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Wihrt/mise/harness/internal/adapters/git"
)

// ruledRepo is a git repository on branch main, isolated from the configuration of the machine.
type ruledRepo struct {
	t   *testing.T
	dir string
}

func newRuledRepo(t *testing.T) ruledRepo {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, key := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_CONFIG_COUNT"} {
		t.Setenv(key, "")
		_ = os.Unsetenv(key)
	}
	r := ruledRepo{t: t, dir: t.TempDir()}
	r.git("init", "-q", "-b", "main")
	return r
}

func (r ruledRepo) git(args ...string) string {
	r.t.Helper()
	code, out := git.NewRunner().Run(r.dir, append([]string{"-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
	if code != 0 {
		r.t.Fatalf("git %v: exit %d", args, code)
	}
	return out
}

// commit writes the files and commits everything.
func (r ruledRepo) commit(files map[string]string) {
	r.t.Helper()
	for name, content := range files {
		file := filepath.Join(r.dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			r.t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			r.t.Fatal(err)
		}
	}
	r.git("add", "-A")
	r.git("commit", "-q", "--allow-empty", "-m", "c")
}

// branch commits base on main, then opens the branch under test.
func (r ruledRepo) branch(base map[string]string) {
	r.t.Helper()
	r.commit(base)
	r.git("checkout", "-q", "-b", "work")
}

// wantRules runs `qg rules` on dir and compares its exit code and standard output.
func wantRules(t *testing.T, dir string, code int, out string, args ...string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	got := run(append([]string{"rules", "--repo", dir}, args...), &stdout, &stderr, noEnv)
	if got != code || stdout.String() != out || stderr.Len() != 0 {
		t.Errorf("%q: exit %d, stdout %q, stderr %q, want %d, %q", args, got, stdout.String(), stderr.String(), code, out)
	}
}

func TestRunRulesExitCodes(t *testing.T) {
	r := newRuledRepo(t)
	r.commit(map[string]string{"mise.toml": "[tools]\ngo = \"1.2\"\n"})
	r.git("tag", "base")
	r.commit(map[string]string{"mise.toml": "# pinned\n[tools]\ngo = \"1.2\"\n"})
	wantRules(t, r.dir, 0, "PASS\n", "--base", "base")
	r.commit(map[string]string{"mise.toml": "[tools]\ngo = \"1.3\"\n"})
	r.git("tag", "raised")
	r.commit(map[string]string{"COVERAGE.md": "x\n"})

	const raised = "TOOL RAISED go 1.2 -> 1.3 in mise.toml\n"
	wantRules(t, r.dir, 0, raised+"PASS\n", "--base", "base", "--head", "raised")
	wantRules(t, r.dir, 1, "RULE FILE COVERAGE.md\n"+raised+"APPROVAL REQUIRED\n", "--base", "base")
	wantRules(t, r.dir, 2, `ERROR: a\n:\x3ax is not a commit git knows: git rev-parse --verify --quiet --end-of-options a\n:\x3ax^{commit} failed with exit 1`+"\nFAIL\n", "--base", "a\n::x")
	wantRules(t, r.dir, 2, "ERROR: unexpected argument \\\"raised\\\"\nFAIL\n", "--base", "base", "raised")
	wantRules(t, r.dir, 2, "ERROR: --base is required\nFAIL\n")
	wantRules(t, r.dir, 2, "ERROR: flag provided but not defined: -nope\nFAIL\n", "--nope")
}

func TestRulesUsesMergeBase(t *testing.T) {
	r := newRuledRepo(t)
	r.branch(map[string]string{"a.go": "package a\n"})
	r.commit(map[string]string{"COVERAGE.md": "x\n"})
	r.git("checkout", "-q", "main")
	r.commit(map[string]string{"stack.toml": "[project]\n", "mise.toml": "[env]\n"})
	r.git("checkout", "-q", "work")

	wantRules(t, r.dir, 1, "RULE FILE COVERAGE.md\nAPPROVAL REQUIRED\n", "--base", "main")
}

func TestRulesUnknownBase(t *testing.T) {
	r := newRuledRepo(t)
	r.commit(map[string]string{"a": "a\n"})
	r.git("checkout", "-q", "--orphan", "other")
	r.commit(map[string]string{"b": "b\n"})

	wantRules(t, r.dir, 2, "ERROR: origin/no-such-base is not a commit git knows: git rev-parse --verify --quiet --end-of-options "+
		"origin/no-such-base^{commit} failed with exit 1\nFAIL\n",
		"--base", "origin/no-such-base")
	ids := r.git("rev-parse", "main", "other")
	wantRules(t, r.dir, 2, "ERROR: main and HEAD have no common ancestor: git merge-base "+strings.Join(strings.Fields(ids), " ")+
		" failed with exit 1\nFAIL\n", "--base", "main")
}

// mise reads [env] in file order: a variable moved after the file that redefines it takes another value.
func TestRulesMiseOrder(t *testing.T) {
	const head, file, tasks = "[env]\n", "_.file = \".env\"\n", "CHECK_TASKS = \"test:go mutation:go\"\n"
	r := newRuledRepo(t)
	r.branch(map[string]string{"mise.toml": head + file + tasks})
	r.commit(map[string]string{"mise.toml": head + tasks + file})
	wantRules(t, r.dir, 1, "RULE FILE mise.toml\nAPPROVAL REQUIRED\n", "--base", "main")
}

// However [tools] is written, a raised version is shown, and a reorder is submitted.
func TestRulesMiseToolForms(t *testing.T) {
	for name, c := range map[string]struct{ before, after, reordered string }{
		"inline": {"tools = { go = \"1.2\", uv = \"1\" }\n", "tools = { go = \"1.3\", uv = \"1\" }\n",
			"tools = { uv = \"1\", go = \"1.3\" }\n"},
		"dotted": {"tools.go = \"1.2\"\ntools.uv = \"1\"\n", "tools.go = '1.3'\ntools.uv = \"1\"\n",
			"tools.uv = \"1\"\ntools.go = \"1.3\"\n"},
		"sub-table": {"[tools.go]\nversion = \"1.2\"\nos = [\"linux\"]\n", "# bumped\n[tools.go]\n\nversion = \"1.3\"\nos = [\"linux\"]\n",
			"[tools.go]\nos = [\"linux\"]\nversion = \"1.3\"\n"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRuledRepo(t)
			r.branch(map[string]string{"mise.toml": c.before})
			r.commit(map[string]string{"mise.toml": c.after})
			var stdout, stderr bytes.Buffer
			code := run([]string{"rules", "--repo", r.dir, "--base", "main"}, &stdout, &stderr, noEnv)
			if code != 0 || !strings.HasPrefix(stdout.String(), "TOOL RAISED go ") {
				t.Errorf("raised: exit %d, %q", code, stdout.String())
			}
			r.commit(map[string]string{"mise.toml": c.reordered})
			wantRules(t, r.dir, 1, "RULE FILE mise.toml\nAPPROVAL REQUIRED\n", "--base", "main")
		})
	}
}

func TestRulesExtraFromBase(t *testing.T) {
	r := newRuledRepo(t)
	r.branch(map[string]string{"stack.toml": "[rules]\nfiles = [\"Makefile\"]\n", "Makefile": "a:\n"})
	r.commit(map[string]string{"stack.toml": "[project]\n", "Makefile": "b:\n"})

	wantRules(t, r.dir, 1, "RULE FILE Makefile\nRULE FILE stack.toml\nAPPROVAL REQUIRED\n", "--base", "main")
}

// The paths are those of the repository even when --repo is a folder of it and git is told to make them relative.
func TestRulesFromSubfolder(t *testing.T) {
	r := newRuledRepo(t)
	r.branch(map[string]string{"stack.toml": "[rules]\nfiles = [\"Makefile\"]\n", "sub/a.go": "package a\n"})
	r.commit(map[string]string{"Makefile": "a:\n"})
	r.git("config", "diff.relative", "true")

	wantRules(t, filepath.Join(r.dir, "sub"), 1, "RULE FILE Makefile\nAPPROVAL REQUIRED\n", "--base", "main")
}

// A name read from the repository stays on its line and opens no workflow command.
func TestRulesEscapesFileNames(t *testing.T) {
	r := newRuledRepo(t)
	r.branch(map[string]string{"a": "a\n"})
	r.commit(map[string]string{".github/é\n::error::x": "a\n"})

	wantRules(t, r.dir, 1, `RULE FILE .github/é\n:\x3aerror:\x3ax`+"\nAPPROVAL REQUIRED\n", "--base", "main")
}

// A raised tool stays shown, not submitted, wherever mise reads its configuration.
func TestRulesMiseDirectories(t *testing.T) {
	r := newRuledRepo(t)
	r.branch(map[string]string{"mise/config.toml": "[tools]\ngo = \"1.2\"\n", ".miserc.toml": "env = [\"a\"]\n"})
	r.commit(map[string]string{"mise/config.toml": "[tools]\ngo = \"1.3\"\n"})
	wantRules(t, r.dir, 0, "TOOL RAISED go 1.2 -> 1.3 in mise/config.toml\nPASS\n", "--base", "main")

	r.commit(map[string]string{".miserc.toml": "env = [\"b\"]\n"})
	wantRules(t, r.dir, 1, "RULE FILE .miserc.toml\nTOOL RAISED go 1.2 -> 1.3 in mise/config.toml\nAPPROVAL REQUIRED\n", "--base", "main")
}
