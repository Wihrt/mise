package app

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Wihrt/mise/harness/internal/domain"
)

type cleanupForge struct {
	prs        map[string]domain.PullRequest
	defaultErr error
	wasErr     error
	based      map[string][]domain.PullRequest // open requests by base branch
	retargetOn error
	log        *workspace // gets "retarget <n> <base>" in its calls
}

func (f *cleanupForge) ByBase(branch string) ([]domain.PullRequest, error) {
	return f.based[branch], nil
}

func (f *cleanupForge) Retarget(number int, base string) error {
	if f.log != nil {
		f.log.calls = append(f.log.calls, fmt.Sprintf("retarget %d %s", number, base))
	}
	return f.retargetOn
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
	tips     map[string]string // local tips; a branch without one is at "head"
	remote   string            // tip of every remote branch; "head" when empty
	failOn   map[string]error  // "worktree", "branch" or "remote"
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
	if w.remote != "" {
		return w.remote, w.remotes[b], nil
	}
	return "head", w.remotes[b], nil
}
func (w *workspace) Tip(b string) (string, error) {
	if t, ok := w.tips[b]; ok {
		return t, nil
	}
	return "head", nil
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

var merged = domain.PullRequest{Number: 7, Base: "main", SHA: "head", MergedAt: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}

func runCleanup(f *cleanupForge, w *workspace, branches []string) (bool, string) {
	var out bytes.Buffer
	ok := NewCleanup(f, w, "/m", &out).Run(branches)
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
	cases := map[string]map[string]domain.PullRequest{
		"open":  {"b": open},
		"no PR": {},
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

func at(base string, h, m int) domain.PullRequest {
	return domain.PullRequest{Number: 9, Base: base, SHA: "head", MergedAt: time.Date(2026, 12, 1, h, m, 0, 0, time.UTC)}
}

func TestLanded(t *testing.T) {
	pr := at("feat/a", 10, 0)
	for name, tc := range map[string]struct {
		prs  map[string]domain.PullRequest
		want bool
	}{
		"base is the default":   {nil, true}, // replaced below
		"base merged after":     {map[string]domain.PullRequest{"feat/a": at("main", 11, 0)}, true},
		"two levels":            {map[string]domain.PullRequest{"feat/a": at("feat/b", 11, 0), "feat/b": at("main", 12, 0)}, true},
		"base merged before":    {map[string]domain.PullRequest{"feat/a": at("main", 9, 0)}, false},
		"base merged same time": {map[string]domain.PullRequest{"feat/a": at("main", 10, 0)}, false},
		"base without request":  {map[string]domain.PullRequest{}, false},
		"base not merged":       {map[string]domain.PullRequest{"feat/a": {Base: "main"}}, false},
		"second level before":   {map[string]domain.PullRequest{"feat/a": at("feat/b", 11, 0), "feat/b": at("main", 10, 30)}, false},
	} {
		p := pr
		if name == "base is the default" {
			p.Base = "main"
		}
		got, err := landed(p, "main", &cleanupForge{prs: tc.prs})
		if err != nil || got != tc.want {
			t.Errorf("%s: got %v, %v, want %v", name, got, err, tc.want)
		}
	}
}

func TestLandedForgeError(t *testing.T) {
	boom := errors.New("boom")
	if got, err := landed(at("feat/a", 10, 0), "main", &cleanupForge{wasErr: boom}); got || !errors.Is(err, boom) {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestCleanupNotLandedFailsAndRemovesNothing(t *testing.T) {
	stacked := at("feat/a", 11, 0)
	stacked.Number = 2
	f := &cleanupForge{prs: map[string]domain.PullRequest{"feat/b": stacked, "feat/a": at("main", 10, 0)}}
	w := &workspace{branches: []string{"feat/b"}}
	ok, out := runCleanup(f, w, nil)
	if ok || out != "NOT LANDED #2: merged into feat/a, not in main\nFAIL\n" || len(w.calls) != 0 {
		t.Fatalf("ok=%v out=%q calls=%v", ok, out, w.calls)
	}
}

func TestCleanupKeepsWhatWouldLoseCode(t *testing.T) {
	f := &cleanupForge{prs: map[string]domain.PullRequest{"a": merged}}
	for name, tc := range map[string]struct {
		w    *workspace
		want string
	}{
		"local commits": {
			&workspace{branches: []string{"a"}, tips: map[string]string{"a": "later"}},
			"KEPT a: local commits after the merged head\nPASS\n"},
		"uncommitted": {
			&workspace{branches: []string{"a"}, trees: []Worktree{{Path: "/w", Branch: "a", Dirty: true}}},
			"KEPT /w: uncommitted changes\nPASS\n"},
		"current directory": {
			&workspace{branches: []string{"a"}, trees: []Worktree{{Path: "/m", Branch: "a"}}},
			"KEPT /m: current directory\nPASS\n"},
		"current directory below": {
			&workspace{branches: []string{"a"}, trees: []Worktree{{Path: "/", Branch: "a"}}},
			"REMOVED worktree /\nREMOVED branch a\nPASS\n"},
		"main worktree": {
			&workspace{branches: []string{"a"}, trees: []Worktree{{Path: "/x", Branch: "a", Main: true}}},
			"KEPT a: checked out in the main worktree\nPASS\n"},
		"remote moved": {
			&workspace{branches: []string{"a"}, remotes: map[string]bool{"a": true}, remote: "later"},
			"REMOVED branch a\nKEPT remote a: commits after the merged head\nPASS\n"},
	} {
		ok, out := runCleanup(f, tc.w, nil)
		if !ok || out != tc.want {
			t.Errorf("%s: ok=%v out=%q, want %q", name, ok, out, tc.want)
		}
	}
}

func TestCleanupKeptLeavesNothingRemoved(t *testing.T) {
	f := &cleanupForge{prs: map[string]domain.PullRequest{"a": merged}}
	for name, w := range map[string]*workspace{
		"local":   {branches: []string{"a"}, tips: map[string]string{"a": "later"}},
		"dirty":   {branches: []string{"a"}, trees: []Worktree{{Path: "/w", Branch: "a", Dirty: true}}},
		"current": {branches: []string{"a"}, trees: []Worktree{{Path: "/m", Branch: "a"}}},
		"main":    {branches: []string{"a"}, trees: []Worktree{{Path: "/x", Branch: "a", Main: true}}},
	} {
		runCleanup(f, w, nil)
		if len(w.calls) != 0 {
			t.Errorf("%s: calls %v", name, w.calls)
		}
	}
}

func TestCleanupCurrentDirectoryIsNotAPrefixMatch(t *testing.T) {
	f := &cleanupForge{prs: map[string]domain.PullRequest{"a": merged}}
	w := &workspace{branches: []string{"a"}, trees: []Worktree{{Path: "/m", Branch: "b"}, {Path: "/mx", Branch: "a"}}}
	_, out := runCleanup(f, w, nil)
	if strings.Contains(out, "KEPT") {
		t.Fatalf("%q", out)
	}
}

func TestCleanupMergedWithoutDateIsLeftAlone(t *testing.T) {
	open := merged
	open.MergedAt = time.Time{}
	w := &workspace{branches: []string{"a"}}
	ok, out := runCleanup(&cleanupForge{prs: map[string]domain.PullRequest{"a": open}}, w, nil)
	if !ok || out != "PASS\n" || len(w.calls) != 0 {
		t.Fatalf("ok=%v out=%q", ok, out)
	}
}

func TestCleanupRetargetsRequestsBasedOnTheBranchBeforeDeletingIt(t *testing.T) {
	w := &workspace{branches: []string{"feat/a"}, remotes: map[string]bool{"feat/a": true}}
	f := &cleanupForge{
		prs:   map[string]domain.PullRequest{"feat/a": merged},
		based: map[string][]domain.PullRequest{"feat/a": {{Number: 8}, {Number: 9}}},
		log:   w,
	}
	ok, out := runCleanup(f, w, nil)
	if !strings.Contains(out, "RETARGETED #8 -> main\nRETARGETED #9 -> main\n") {
		t.Fatalf("out %q", out)
	}
	want := "branch feat/a,retarget 8 main,retarget 9 main,remote feat/a"
	if got := strings.Join(w.calls, ","); !ok || got != want {
		t.Fatalf("ok=%v calls %q, want %q", ok, got, want)
	}
}

func TestCleanupKeepsTheRemoteWhenARetargetFails(t *testing.T) {
	w := &workspace{branches: []string{"feat/a"}, remotes: map[string]bool{"feat/a": true}}
	f := &cleanupForge{
		prs:        map[string]domain.PullRequest{"feat/a": merged},
		based:      map[string][]domain.PullRequest{"feat/a": {{Number: 8}}},
		retargetOn: errors.New("boom"),
	}
	ok, out := runCleanup(f, w, nil)
	if !ok || !strings.Contains(out, "KEPT remote feat/a: !8 could not be retargeted to main: boom\n") || strings.Contains(out, "REMOVED remote") {
		t.Fatalf("ok=%v out=%q", ok, out)
	}
	if got := strings.Join(w.calls, ","); got != "branch feat/a" {
		t.Fatalf("calls %q", got)
	}
}
