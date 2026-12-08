package app

import (
	"strings"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain"
)

// fieldsParser reads a command as one invocation per ";", cut on blanks.
type fieldsParser struct{}

func (fieldsParser) Parse(command string) []domain.Invocation {
	var invs []domain.Invocation
	for _, seg := range strings.Split(command, ";") {
		invs = append(invs, domain.Invocation{Words: strings.Fields(seg)})
	}
	return invs
}

// fakeRepo is a repository whose every directory exists.
type fakeRepo struct {
	main      bool
	ignored   bool
	def, cur  string
	home      string
	root      string
	misplaced bool
}

func (f fakeRepo) Exists(string) bool                         { return true }
func (f fakeRepo) InMainCheckout(string) bool                 { return f.main }
func (f fakeRepo) Ignored(string, string) bool                { return f.ignored }
func (f fakeRepo) WorktreeHome(string) (string, string, bool) { return f.home, f.root, f.misplaced }
func (f fakeRepo) Default(string) string                      { return f.def }
func (f fakeRepo) Current(string) string                      { return f.cur }

type fakeKube string

func (f fakeKube) Current() string { return string(f) }

type fakeAgents map[string]string

func (f fakeAgents) Model(agentType string) string { return f[agentType] }

func bash(command string) domain.Request {
	return domain.Request{Tool: "Bash", Command: command, Cwd: "/repo"}
}

func check(t *testing.T, p Policy, req domain.Request, want domain.Verdict) {
	t.Helper()
	if got := p.Evaluate(req); got.Verdict != want {
		t.Errorf("Evaluate(%+v) = %v (%s), want %v", req, got.Verdict, got.Reason, want)
	}
}

func TestNeverMerge(t *testing.T) {
	feature := fakeRepo{def: "main", cur: "feat"}
	onMain := fakeRepo{def: "main", cur: "main"}
	tests := []struct {
		name    string
		repo    fakeRepo
		command string
		want    domain.Verdict
	}{
		{"forge merge", feature, "gh -R o/r pr merge 12", domain.Deny},
		{"forge merge help", feature, "glab mr merge --help", domain.Allow},
		{"forge view", feature, "gh pr view 12", domain.Allow},
		{"push a branch", feature, "git push -u origin feat", domain.Allow},
		{"bare push on the default branch", onMain, "git push", domain.Deny},
		{"refspec to the default branch", feature, "git push origin HEAD:refs/heads/main", domain.Deny},
		{"forced refspec to the default branch", feature, "git push origin +main", domain.Deny},
		{"force without lease", feature, "git push -uf origin feat", domain.Deny},
		{"force with lease", feature, "git push --force-with-lease origin feat", domain.Allow},
		{"merge on the default branch", onMain, "git merge feat", domain.Deny},
		{"merge on a branch", feature, "git merge origin/main", domain.Allow},
		{"second command of a line", feature, "git status; gh pr merge", domain.Deny},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			check(t, NewNeverMerge(fieldsParser{}, tt.repo), bash(tt.command), tt.want)
		})
	}
}

func TestRequireWorktree(t *testing.T) {
	edit := domain.Request{Tool: "Edit", Path: "/repo/a.go", Cwd: "/repo"}
	misplaced := fakeRepo{home: "/m/.claude/worktrees", misplaced: true}
	tests := []struct {
		name string
		repo fakeRepo
		req  domain.Request
		want domain.Verdict
	}{
		{"edit in the main checkout", fakeRepo{main: true}, edit, domain.Deny},
		{"edit of an ignored file", fakeRepo{main: true, ignored: true}, edit, domain.Allow},
		{"edit in a worktree", fakeRepo{}, edit, domain.Allow},
		{"commit in the main checkout", fakeRepo{main: true}, bash("git -c user.name=x commit -m y"), domain.Deny},
		{"commit in a worktree", fakeRepo{}, bash("git commit -m y"), domain.Allow},
		{"status in the main checkout", fakeRepo{main: true}, bash("git status"), domain.Allow},
		{"edit in a misplaced worktree", misplaced, edit, domain.Deny},
		{"commit in a misplaced worktree", misplaced, bash("git commit -m y"), domain.Deny},
		{"commit -C in a misplaced worktree", misplaced, bash("git -C /elsewhere commit -m y"), domain.Deny},
		{"status in a misplaced worktree", misplaced, bash("git status"), domain.Allow},
		{"edit of an ignored file in a misplaced worktree", fakeRepo{home: "/m/.claude/worktrees", misplaced: true, ignored: true}, edit, domain.Deny},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			check(t, NewRequireWorktree(fieldsParser{}, tt.repo, tt.repo), tt.req, tt.want)
		})
	}
}

func TestSubagentModel(t *testing.T) {
	agents := fakeAgents{"implementer": "sonnet", "planner": "opus"}
	agent := func(model, kind, description string) domain.Request {
		return domain.Request{Tool: "Agent", Model: model, SubagentType: kind, Description: description}
	}
	tests := []struct {
		name         string
		defaultModel string
		req          domain.Request
		want         domain.Verdict
	}{
		{"sonnet", "", agent("sonnet", "", ""), domain.Allow},
		{"opus", "", agent("claude-opus-5-5", "", "task review"), domain.Deny},
		{"opus for the final review", "", agent("opus", "", "Revue finale de la pile"), domain.Allow},
		{"fork", "", agent("sonnet", "fork", ""), domain.Deny},
		{"no model, agent file says sonnet", "", agent("", "implementer", ""), domain.Allow},
		{"no model, agent file says opus, no default", "", agent("", "planner", ""), domain.Deny},
		{"no model, default sonnet", "claude-sonnet-5-5", agent("", "", ""), domain.Allow},
		{"no model, default opus", "opus", agent("", "", ""), domain.Deny},
		{"another tool", "", domain.Request{Tool: "Bash", Model: "opus"}, domain.Allow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			check(t, NewSubagentModel(agents, tt.defaultModel), tt.req, tt.want)
		})
	}
}

func TestAgentGuard(t *testing.T) {
	write := func(path string) domain.Request {
		return domain.Request{Tool: "Write", Path: path, Cwd: "/repo"}
	}
	tests := []struct {
		name string
		role string
		req  domain.Request
		want domain.Verdict
	}{
		{"acceptance-writer writes a test", "acceptance-writer", write("pkg/calc_test.go"), domain.Allow},
		{"acceptance-writer writes under tests/", "acceptance-writer", write("/repo/tests/api/x.bru"), domain.Allow},
		{"acceptance-writer writes production code", "acceptance-writer", write("pkg/calc.go"), domain.Deny},
		{"implementer writes production code", "implementer", write("pkg/calc.go"), domain.Allow},
		{"implementer pushes", "implementer", bash("git -C /repo push"), domain.Deny},
		{"implementer commits", "implementer", bash("git commit -m x"), domain.Allow},
		{"unknown role pushes", "reviewer", bash("git push"), domain.Allow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			check(t, NewAgentGuard(fieldsParser{}, tt.role), tt.req, tt.want)
		})
	}
}

func TestClusterGuard(t *testing.T) {
	tests := []struct {
		name    string
		context string
		command string
		want    domain.Verdict
	}{
		{"kubectl write", "prod", "kubectl -n app delete pod x", domain.Ask},
		{"kubectl read", "prod", "kubectl auth can-i create jobs", domain.Allow},
		{"kubectl dry run", "prod", "kubectl apply --dry-run=server -f a.yaml", domain.Allow},
		{"kubectl write on kind", "kind-dev", "kubectl apply -f a.yaml", domain.Allow},
		{"explicit context wins over the current one", "kind-dev", "kubectl --context=prod apply -f a.yaml", domain.Ask},
		{"rollout status", "prod", "kubectl rollout status deploy/x", domain.Allow},
		{"rollout restart", "prod", "kubectl rollout restart deploy/x", domain.Ask},
		{"helm template", "prod", "helm template app ./chart", domain.Allow},
		{"flux export", "prod", "flux create source git x --export", domain.Allow},
		{"argocd sync on kind", "kind-dev", "argocd app sync blog", domain.Ask},
		{"tofu plan", "prod", "tofu plan -out=plan", domain.Allow},
		{"tofu state rm", "prod", "tofu state rm a.b", domain.Ask},
		{"wrapped write", "prod", "NO_PROXY=x sudo helm upgrade app ./chart", domain.Ask},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			check(t, NewClusterGuard(fieldsParser{}, fakeKube(tt.context)), bash(tt.command), tt.want)
		})
	}
}

func TestRequireWorktreeMisplacedReason(t *testing.T) {
	repo := fakeRepo{home: "/m/.claude/worktrees", root: "/w/feat", misplaced: true}
	p := NewRequireWorktree(fieldsParser{}, repo, repo)
	for _, req := range []domain.Request{
		{Tool: "Edit", Path: "/repo/a.go", Cwd: "/repo"},
		bash("git commit -m y"),
	} {
		reason := p.Evaluate(req).Reason
		for _, want := range []string{"/m/.claude/worktrees", "git worktree add /m/.claude/worktrees/", "git worktree move /w/feat /m/.claude/worktrees/feat"} {
			if !strings.Contains(reason, want) {
				t.Errorf("reason %q lacks %q", reason, want)
			}
		}
	}
	main := NewRequireWorktree(fieldsParser{}, fakeRepo{main: true, home: "/m/.claude/worktrees", misplaced: true}, fakeRepo{main: true, home: "/m/.claude/worktrees", misplaced: true})
	want := "Edits in the main checkout are blocked: /repo/a.go. Create or enter a git worktree first, then edit the file there."
	if got := main.Evaluate(domain.Request{Tool: "Edit", Path: "/repo/a.go", Cwd: "/repo"}).Reason; got != want {
		t.Errorf("main checkout reason = %q, want %q", got, want)
	}
}

// dirRepo knows the main clone and the worktree by directory.
type dirRepo struct{}

func (dirRepo) Exists(string) bool                         { return true }
func (dirRepo) InMainCheckout(dir string) bool             { return dir == "/repo" }
func (dirRepo) Ignored(string, string) bool                { return false }
func (dirRepo) WorktreeHome(string) (string, string, bool) { return "", "", false }

func TestRequireWorktreeFollowsCd(t *testing.T) {
	const worktree = "/repo/.claude/worktrees/w"
	inv := func(scope string, words ...string) domain.Invocation {
		return domain.Invocation{Words: words, Scope: scope}
	}
	commit := []string{"git", "commit", "-m", "x"}
	tests := []struct {
		name   string
		parser CommandParser
		cwd    string
		want   domain.Verdict
	}{
		{"cd to worktree", scopedParser{inv("", "cd", worktree), inv("", commit...)}, "/repo", domain.Allow},
		{"cd to clone", scopedParser{inv("", "cd", "/repo"), inv("", commit...)}, worktree, domain.Deny},
		{"subshell", scopedParser{inv("1", "cd", worktree), inv("", commit...)}, "/repo", domain.Deny},
		{"-C after cd", scopedParser{inv("", "cd", worktree), inv("", "git", "-C", "/repo", "commit", "-m", "x")}, worktree, domain.Deny},
		{"computed cd", scopedParser{inv("", "cd", "$W"), inv("", commit...)}, "/repo", domain.Deny},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := NewRequireWorktree(tt.parser, dirRepo{}, dirRepo{})
			got := p.Evaluate(domain.Request{Tool: "Bash", Command: "x", Cwd: tt.cwd})
			if got.Verdict != tt.want {
				t.Fatalf("verdict = %v, want %v (%s)", got.Verdict, tt.want, got.Reason)
			}
			if tt.want == domain.Deny && !strings.Contains(got.Reason, "/repo") {
				t.Errorf("reason %q does not name /repo", got.Reason)
			}
		})
	}
}
