package app

import (
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain"
)

// wrapped are the ways the same command is launched: every guard has to see through them.
func wrapped(command string) []string {
	return []string{
		command,
		"nohup " + command,
		"rtk " + command,
		"rtk bypass " + command,
		"rtk proxy " + command,
		"setsid " + command,
		"flock /tmp/lock " + command,
		"ionice -c 3 " + command,
		"stdbuf -oL " + command,
		"taskset -c 0 " + command,
		"chrt 10 " + command,
		"mise exec node@20 " + command,
		"\\" + command,
		"mise exec -- " + command,
		"mise x node@24 -- " + command,
		"timeout 60 " + command,
		"nice -n 5 " + command,
		"sudo -u x " + command,
		"sudo -Hu x " + command,
		"sudo -nu x " + command,
		"env -i A=b " + command,
		"xargs " + command,
		"time -p " + command,
	}
}

func TestEveryGuardSeesThroughTheWrappers(t *testing.T) {
	kube := fakeKube("prod")
	t.Run("require-worktree", func(t *testing.T) {
		for _, c := range wrapped("git commit -m y") {
			check(t, NewRequireWorktree(fieldsParser{}, fakeRepo{main: true}, fakeRepo{main: true}), bash(c), domain.Deny)
		}
		check(t, NewRequireWorktree(fieldsParser{}, fakeRepo{main: true}, fakeRepo{main: true}), bash("/usr/bin/git commit -m y"), domain.Deny)
		check(t, NewRequireWorktree(fieldsParser{}, fakeRepo{}, fakeRepo{}), bash("nohup git commit -m y"), domain.Allow)
	})
	t.Run("never-merge", func(t *testing.T) {
		for _, c := range wrapped("git push --force origin feat") {
			check(t, NewNeverMerge(fieldsParser{}, fakeRepo{def: "main", cur: "feat"}), bash(c), domain.Deny)
		}
		check(t, NewNeverMerge(fieldsParser{}, fakeRepo{def: "main", cur: "feat"}), bash("/usr/bin/git push --force origin feat"), domain.Deny)
		check(t, NewNeverMerge(fieldsParser{}, fakeRepo{def: "main", cur: "feat"}), bash("timeout 60 git push --force origin feat"), domain.Deny)
		check(t, NewNeverMerge(fieldsParser{}, fakeRepo{def: "main", cur: "feat"}), bash("timeout 60 git push origin feat"), domain.Allow)
	})
	t.Run("agent-guard", func(t *testing.T) {
		for _, c := range wrapped("git push origin feat") {
			check(t, NewAgentGuard(fieldsParser{}, "implementer"), bash(c), domain.Deny)
		}
		check(t, NewAgentGuard(fieldsParser{}, "implementer"), bash("/usr/bin/git push"), domain.Deny)
	})
	t.Run("cluster-guard", func(t *testing.T) {
		for _, c := range wrapped("kubectl -n app delete pod x") {
			check(t, NewClusterGuard(fieldsParser{}, kube), bash(c), domain.Ask)
		}
		check(t, NewClusterGuard(fieldsParser{}, kube), bash("/usr/local/bin/kubectl delete pod x"), domain.Ask)
		check(t, NewClusterGuard(fieldsParser{}, kube), bash("nohup kubectl get pods"), domain.Allow)
	})
	t.Run("tooling-guard", func(t *testing.T) {
		repos := fakeToplevel{"/repo": "/repo"}
		for _, c := range append(wrapped("git commit -m feat:x"), "/usr/bin/git commit -m feat:x") {
			auditor := &fakeAuditor{missing: []string{"MISSING m"}}
			got := NewToolingGuard(fieldsParser{}, repos, &fakeIndex{}, everything{}, auditor).Evaluate(bash(c))
			if got.Verdict != domain.Deny {
				t.Errorf("%q: %v", c, got)
			}
		}
	})
}
