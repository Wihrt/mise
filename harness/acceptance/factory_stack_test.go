package acceptance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const fsPlan = "# Plan\n\n### Task 1: un\n\n**Slug** `alpha`\n\n### Task 2: deux\n\n**Slug** `beta`\n"

// fsRepo returns a clone where a run delivered the plan's two tasks, the first one in two passes.
func fsRepo(t *testing.T) (r *repo, alpha, beta string) {
	t.Helper()
	r = fgRepo(t)
	r.sh("git", "config", "factory.target", "main")
	r.commit(files{fgPlanPath: fsPlan}, "docs(plan): plan")
	r.commit(files{"alpha_test.txt": "1"}, "test(alpha): acceptance")
	r.commit(files{"alpha.txt": "1"}, "feat(alpha): première tâche")
	alpha = r.commit(files{"alpha.txt": "2"}, "fix(alpha): écart de la revue")
	r.commit(files{"beta_test.txt": "1"}, "test(beta): acceptance")
	beta = r.commit(files{"beta.txt": "1"}, "feat(beta): deuxième tâche")
	return r, alpha, beta
}

// [ARN-002] one branch per task, each on the one below, cut at the task's last commit.
func TestARN002_TheStackHasOneBranchPerTaskOnTheOneBelow(t *testing.T) {
	r, alpha, beta := fsRepo(t)
	code, out := fgFactory(t, r, "stack")
	want := "factory/essai-alpha\tmain\t" + alpha + "\tfeat(alpha): première tâche\n" +
		"factory/essai-beta\tfactory/essai-alpha\t" + beta + "\tfeat(beta): deuxième tâche\n"
	if code != 0 || out != want {
		t.Errorf("exit %d, output:\n%s\nwant exit 0 and:\n%s", code, out, want)
	}
}

// [ARN-003] a task of the plan without its commits: no stack at all, and the task is named.
func TestARN003_AMissingTaskGivesNoStack(t *testing.T) {
	r, _, _ := fsRepo(t)
	r.sh("git", "reset", "-q", "--hard", "HEAD~2")
	code, out := fgFactory(t, r, "stack")
	if code != 2 || !strings.Contains(out, "beta") || strings.Contains(out, "factory/essai-alpha") {
		t.Errorf("exit %d, output %q, want exit 2, the task beta named and no branch", code, out)
	}
}

// fsForge is a fake gh and glab: each `create` is written to the log, and `list` counts the ones of the branch asked for.
const fsForge = `#!/usr/bin/env bash
set -euo pipefail
log=@LOG@
verb=$2
shift 2
while [ $# -gt 0 ]; do
	case "$1" in
		--head | --source-branch) head=$2; shift ;;
		--base | --target-branch) base=$2; shift ;;
		--title) title=$2; shift ;;
	esac
	shift
done
touch "$log"
case "$verb" in
	list) n=$(grep -c "^$head	" "$log" || true); if [ "$(basename "$0")" = gh ]; then echo "$n"; else jq -n "[range($n)]"; fi ;;
	create) printf '%s\t%s\t%s\n' "$head" "$base" "$title" >>"$log" ;;
esac
`

// fsForgeBin is a folder with the fake gh and glab, and the log of the merge requests they opened.
func fsForgeBin(t *testing.T) (bin, log string) {
	t.Helper()
	bin, log = t.TempDir(), filepath.Join(t.TempDir(), "forge")
	for _, name := range []string{"gh", "glab"} {
		p := filepath.Join(bin, name)
		write(t, p, strings.ReplaceAll(fsForge, "@LOG@", log))
		if err := os.Chmod(p, 0o700); err != nil { //nolint:gosec // G302: a script of the test
			t.Fatal(err)
		}
	}
	return bin, log
}

// fsRemote gives the clone an origin of the forge's URL, served by a bare repository.
func fsRemote(t *testing.T, r *repo, url string) string {
	t.Helper()
	remote := filepath.Join(t.TempDir(), "depot.git")
	r.sh("git", "init", "-q", "--bare", "-b", "main", remote)
	r.sh("git", "config", "url."+remote+".insteadOf", url)
	r.sh("git", "remote", "add", "origin", url)
	return remote
}

// [ARN-004] [ARN-005] every branch is pushed with its merge request on the one below, once, on both forges.
func TestARN004_ARN005_OneMergeRequestPerTaskAndASecondPublicationAddsNone(t *testing.T) {
	for name, url := range map[string]string{"gh": "https://github.com/essai/depot.git", "glab": "https://gitlab.example/essai/depot.git"} {
		t.Run(name, func(t *testing.T) {
			r, alpha, beta := fsRepo(t)
			remote := fsRemote(t, r, url)
			bin, log := fsForgeBin(t)
			fabroCopy(t, fabroRoot(t), r.dir, "mise-tasks/factory/publish-stack")
			write(t, filepath.Join(r.dir, "mise.toml"), "[settings]\noffline = true\n")
			mkdir(t, filepath.Join(r.dir, ".tdd"))
			if err := os.Symlink(qg, filepath.Join(r.dir, ".tdd", "qg")); err != nil {
				t.Fatal(err)
			}
			env := []string{"PATH=" + bin + ":" + os.Getenv("PATH")}
			want := "factory/essai-alpha\tmain\tfeat(alpha): première tâche\nfactory/essai-beta\tfactory/essai-alpha\tfeat(beta): deuxième tâche\n"
			for _, pass := range []string{"first", "second"} {
				if code, out := run(t, r.dir, env, "mise", "run", "factory:publish-stack"); code != 0 {
					t.Fatalf("%s publication: exit %d\n%s", pass, code, out)
				}
				if got := read(t, log); got != want {
					t.Errorf("%s publication, merge requests:\n%s\nwant:\n%s", pass, got, want)
				}
			}
			for branch, sha := range map[string]string{"factory/essai-alpha": alpha, "factory/essai-beta": beta} {
				if got := strings.TrimSpace(r.sh("git", "--git-dir", remote, "rev-parse", "refs/heads/"+branch)); got != sha {
					t.Errorf("%s is at %s, want %s", branch, got, sha)
				}
			}
		})
	}
}
