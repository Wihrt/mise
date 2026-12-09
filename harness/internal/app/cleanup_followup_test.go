package app

import (
	"bytes"
	"errors"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain"
)

func TestCleanupWithoutVerdictPrintsNoPassNorBareFail(t *testing.T) {
	for name, tc := range map[string]struct {
		forge *cleanupForge
		want  string
		ok    bool
	}{
		"pass": {&cleanupForge{}, "", true},
		"fail": {&cleanupForge{wasErr: errors.New("boom")}, "FAIL a: boom\n", false},
	} {
		w := &workspace{branches: []string{"a"}}
		var out bytes.Buffer
		ok := NewCleanup(tc.forge, w, "/m", &out).WithoutVerdict().Run(nil)
		if ok != tc.ok || out.String() != tc.want {
			t.Errorf("%s: ok=%v out=%q", name, ok, out.String())
		}
	}
}

func TestCleanupWithoutLocalBranchTidiesOnlyTheRemote(t *testing.T) {
	f := &cleanupForge{prs: map[string]domain.PullRequest{"feat/a": merged}}
	w := &workspace{
		trees:   []Worktree{{Path: "/m", Branch: "main", Main: true}},
		remotes: map[string]bool{"feat/a": true},
	}
	var out bytes.Buffer
	ok := NewCleanup(f, noLocal{w}, "/m", &out).Run([]string{"feat/a"})
	if !ok || out.String() != "REMOVED remote feat/a\nPASS\n" || len(w.calls) != 1 || w.calls[0] != "remote feat/a" {
		t.Fatalf("ok=%v out=%q calls=%v", ok, out.String(), w.calls)
	}
}

// noLocal is a workspace where no branch exists locally.
type noLocal struct{ *workspace }

func (noLocal) Tip(string) (string, error) { return "", domain.ErrNoBranch }
