package app

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Wihrt/mise/harness/internal/domain"
)

type cleanupForge struct {
	prs        map[string]domain.PullRequest
	defaultErr error
	wasErr     error
}

func (f *cleanupForge) WasHead(branch string) (domain.PullRequest, bool, error) {
	pr, ok := f.prs[branch]
	return pr, ok, f.wasErr
}

func (f *cleanupForge) Default() (string, error) { return "main", f.defaultErr }

type workspace struct {
	trees    []Worktree
	branches []string
	remotes  map[string]bool
	failOn   map[string]error // "worktree", "branch" or "remote"
	calls    []string
	fetchErr error
	listErr  error
}

func (w *workspace) Fetch() error { return w.fetchErr }
func (w *workspace) Worktrees() ([]Worktree, error) {
	return w.trees, w.listErr
}
func (w *workspace) Branches() ([]string, error) { return w.branches, nil }
func (w *workspace) Remote(b string) (string, bool, error) {
	return "sha", w.remotes[b], nil
}
func (w *workspace) RemoveWorktree(p string) error {
	w.calls = append(w.calls, "worktree "+p)
	return w.failOn["worktree"]
}
func (w *workspace) DeleteBranch(b string) error {
	w.calls = append(w.calls, "branch "+b)
	return w.failOn["branch"]
}
func (w *workspace) DeleteRemote(b string) error {
	w.calls = append(w.calls, "remote "+b)
	return w.failOn["remote"]
}

var merged = domain.PullRequest{Base: "main", MergedAt: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}

func runCleanup(f *cleanupForge, w *workspace, branches []string) (bool, string) {
	var out bytes.Buffer
	ok := NewCleanup(f, w, &out).Run(branches)
	return ok, out.String()
}

func TestCleanupRemovesAMergedBranchInOrder(t *testing.T) {
	f := &cleanupForge{prs: map[string]domain.PullRequest{"feat/a": merged}}
	w := &workspace{
		trees:    []Worktree{{Path: "/m", Branch: "main", Main: true}, {Path: "/w a", Branch: "feat/a"}},
		branches: []string{"main", "feat/a"},
		remotes:  map[string]bool{"feat/a": true},
	}
	ok, out := runCleanup(f, w, nil)
	want := "REMOVED worktree /w a\nREMOVED branch feat/a\nREMOVED remote feat/a\nPASS\n"
	if !ok || out != want {
		t.Fatalf("ok=%v out=%q, want %q", ok, out, want)
	}
	if got := strings.Join(w.calls, ","); got != "worktree /w a,branch feat/a,remote feat/a" {
		t.Fatalf("calls %q", got)
	}
}

func TestCleanupLeavesTheRestAlone(t *testing.T) {
	open := domain.PullRequest{Base: "main"}
	elsewhere := merged
	elsewhere.Base = "other"
	cases := map[string]map[string]domain.PullRequest{
		"open":       {"b": open},
		"no PR":      {},
		"other base": {"b": elsewhere},
	}
	for name, prs := range cases {
		w := &workspace{branches: []string{"b"}}
		ok, out := runCleanup(&cleanupForge{prs: prs}, w, nil)
		if !ok || out != "PASS\n" || len(w.calls) != 0 {
			t.Errorf("%s: ok=%v out=%q calls=%v", name, ok, out, w.calls)
		}
	}
}

func TestCleanupNamedBranchesOnly(t *testing.T) {
	f := &cleanupForge{prs: map[string]domain.PullRequest{"a": merged, "b": merged}}
	w := &workspace{branches: []string{"a", "b"}}
	runCleanup(f, w, []string{"b"})
	if got := strings.Join(w.calls, ","); got != "branch b" {
		t.Fatalf("calls %q", got)
	}
}

func TestCleanupSkipsAnAbsentRemote(t *testing.T) {
	f := &cleanupForge{prs: map[string]domain.PullRequest{"a": merged}}
	w := &workspace{branches: []string{"a"}}
	ok, out := runCleanup(f, w, nil)
	if !ok || out != "REMOVED branch a\nPASS\n" || len(w.calls) != 1 {
		t.Fatalf("ok=%v out=%q calls=%v", ok, out, w.calls)
	}
}

func TestCleanupFailsBeforeRemovingWhenTheEnvironmentFails(t *testing.T) {
	f := &cleanupForge{prs: map[string]domain.PullRequest{"a": merged}}
	boom := errors.New("boom")
	for name, tc := range map[string]struct {
		f *cleanupForge
		w *workspace
	}{
		"fetch":    {f, &workspace{branches: []string{"a"}, fetchErr: boom}},
		"default":  {&cleanupForge{prs: f.prs, defaultErr: boom}, &workspace{branches: []string{"a"}}},
		"worktree": {f, &workspace{branches: []string{"a"}, listErr: boom}},
	} {
		ok, out := runCleanup(tc.f, tc.w, nil)
		if ok || out != "FAIL boom\n" || len(tc.w.calls) != 0 {
			t.Errorf("%s: ok=%v out=%q calls=%v", name, ok, out, tc.w.calls)
		}
	}
}

func TestCleanupFailureStopsOneBranchOnly(t *testing.T) {
	boom := errors.New("boom")
	f := &cleanupForge{prs: map[string]domain.PullRequest{"a": merged, "b": merged}}
	for step, wantCalls := range map[string]string{
		"worktree": "worktree /a,branch b",
		"branch":   "worktree /a,branch a,branch b",
		"remote":   "worktree /a,branch a,remote a,branch b",
	} {
		w := &workspace{
			trees:    []Worktree{{Path: "/a", Branch: "a"}},
			branches: []string{"a", "b"},
			remotes:  map[string]bool{"a": true},
			failOn:   map[string]error{step: boom},
		}
		ok, out := runCleanup(f, w, nil)
		if ok || !strings.Contains(out, "FAIL a: boom\n") || !strings.HasSuffix(out, "FAIL\n") {
			t.Errorf("%s: ok=%v out=%q", step, ok, out)
		}
		if got := strings.Join(w.calls, ","); got != wantCalls {
			t.Errorf("%s: calls %q, want %q", step, got, wantCalls)
		}
	}
}

func TestCleanupFailsOnAForgeError(t *testing.T) {
	f := &cleanupForge{wasErr: errors.New("no forge")}
	ok, out := runCleanup(f, &workspace{branches: []string{"a"}}, nil)
	if ok || out != "FAIL a: no forge\nFAIL\n" {
		t.Fatalf("ok=%v out=%q", ok, out)
	}
}
