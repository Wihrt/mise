package github

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Wihrt/mise/harness/internal/domain"
)

const repoPath = "repos/{owner}/{repo}"

// reply is what the fake gh says to one call; with a failure, it writes it on stderr and exits 1.
type reply struct{ out, fail string }

// fakeGh puts on the PATH a gh that records each call and answers the n-th one with the
// n-th reply, then with the last one, up to 200 calls so that a loop which should have
// stopped fails its test instead of hanging it. It returns the calls made so far.
func fakeGh(t *testing.T, replies ...reply) func() []string {
	t.Helper()
	dir := t.TempDir()
	write := func(name, content string, mode os.FileMode) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), mode); err != nil {
			t.Fatal(err)
		}
	}
	for i, r := range replies {
		names := []string{strconv.Itoa(i + 1)}
		if i == len(replies)-1 {
			names = append(names, "last")
		}
		for _, n := range names {
			write("out-"+n, r.out, 0o600)
			if r.fail != "" {
				write("fail-"+n, r.fail, 0o600)
			}
		}
	}
	write("gh", `#!/bin/sh
d=$(dirname "$0")
echo "$*" >>"$d/calls"
n=$(($(wc -l <"$d/calls")))
[ "$n" -le 200 ] || { echo "gh: called too many times" >&2; exit 1; }
[ -f "$d/out-$n" ] || n=last
cat "$d/out-$n"
[ ! -f "$d/fail-$n" ] || { cat "$d/fail-$n" >&2; exit 1; }
`, 0o700)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return func() []string {
		calls, err := os.ReadFile(filepath.Join(dir, "calls")) //nolint:gosec // G304: path made by the test
		if err != nil {
			return nil
		}
		return strings.Split(strings.TrimSpace(string(calls)), "\n")
	}
}

func say(answers ...string) []reply {
	replies := make([]reply, len(answers))
	for i, a := range answers {
		replies[i] = reply{out: a}
	}
	return replies
}

func get(path string) string { return "api -X GET " + repoPath + path }

func called(t *testing.T, calls func() []string, want ...string) {
	t.Helper()
	if got := calls(); !slices.Equal(got, want) {
		t.Errorf("calls\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func newForge(t *testing.T) *Forge {
	t.Helper()
	return NewForge(t.TempDir(), domain.Timing{Interval: time.Millisecond, Timeout: time.Minute})
}

// pullJSON is a pull request of this repository as REST says it.
func pullJSON(number int, head string, more map[string]any) string {
	p := map[string]any{
		"number": number, "html_url": "https://github.com/Octo/Repo/pull/" + strconv.Itoa(number), "state": "open",
		"head": map[string]any{"ref": head, "sha": "abc", "repo": map[string]any{"full_name": "Octo/Repo"}},
		"base": map[string]any{"ref": "main", "repo": map[string]any{"full_name": "Octo/Repo"}},
	}
	for k, v := range more {
		p[k] = v
	}
	out, _ := json.Marshal(p)
	return string(out)
}

func array(items ...string) string { return "[" + strings.Join(items, ",") + "]" }

func fork(number int, head string, repo any) string {
	return pullJSON(number, head, map[string]any{"head": map[string]any{"ref": head, "repo": repo}})
}

func numbers(prs []domain.PullRequest) []int {
	res := make([]int, len(prs))
	for i, p := range prs {
		res[i] = p.Number
	}
	return res
}

func TestGetByNumberReadsThatPullRequest(t *testing.T) {
	calls := fakeGh(t, say(pullJSON(3, "feat/a", map[string]any{"draft": true}))...)
	got, err := newForge(t).Get("3")
	want := domain.PullRequest{
		Number: 3, URL: "https://github.com/Octo/Repo/pull/3", Head: "feat/a", Base: "main",
		SHA: "abc", State: "open", Open: true, Draft: true,
	}
	if err != nil || got != want {
		t.Errorf("got %+v, %v", got, err)
	}
	called(t, calls, get("/pulls/3"))
}

func TestGetReadsAMergedRequestAsMerged(t *testing.T) {
	fakeGh(t, say(pullJSON(3, "feat/a", map[string]any{"state": "closed", "merged_at": "2026-12-01T10:00:00Z"}))...)
	got, err := newForge(t).Get("3")
	if err != nil || got.State != "merged" || got.Open {
		t.Fatalf("got %+v, %v", got, err)
	}
	if want := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC); !got.MergedAt.Equal(want) {
		t.Errorf("MergedAt = %v, want %v", got.MergedAt, want)
	}
}

func TestGetByURLIgnoresCaseAndWhatFollowsTheNumber(t *testing.T) {
	calls := fakeGh(t, say(pullJSON(3, "feat/a", nil))...)
	got, err := newForge(t).Get("https://github.com/octo/repo/pull/3/files")
	if err != nil || got.Number != 3 {
		t.Errorf("got %+v, %v", got, err)
	}
	called(t, calls, get("/pulls/3"))
}

func TestGetRefusesTheURLOfAnotherRepository(t *testing.T) {
	fakeGh(t, say(pullJSON(3, "feat/a", nil))...)
	_, err := newForge(t).Get("https://github.com/someone/elsewhere/pull/3")
	if err == nil || !strings.Contains(err.Error(), "not a pull request of this clone") {
		t.Errorf("err %v", err)
	}
}

func TestGetByBranchReadsItsOpenRequest(t *testing.T) {
	calls := fakeGh(t, say(array(pullJSON(3, "feat/a", nil)))...)
	got, err := newForge(t).Get("feat/a")
	if err != nil || got.Number != 3 {
		t.Errorf("got %+v, %v", got, err)
	}
	called(t, calls, get("/pulls?state=open&head={owner}:feat%2Fa&per_page=100&page=1"))
}

func TestGetByBranchWithoutAnOpenRequestReadsItsLatestOne(t *testing.T) {
	merged := map[string]any{"state": "closed", "merged_at": "2026-12-01T10:00:00Z"}
	calls := fakeGh(t, say(`[]`, array(pullJSON(3, "feat/a", merged), pullJSON(7, "feat/a", merged)))...)
	got, err := newForge(t).Get("feat/a")
	if err != nil || got.Number != 7 || got.State != "merged" {
		t.Errorf("got %+v, %v", got, err)
	}
	called(t, calls, get("/pulls?state=open&head={owner}:feat%2Fa&per_page=100&page=1"),
		get("/pulls?state=all&head={owner}:feat%2Fa&per_page=100&page=1"))
}

func TestByHeadDropsForks(t *testing.T) {
	fakeGh(t, say(array(fork(9, "feat/a", map[string]any{"full_name": "someone/repo"})))...)
	if got, found, err := newForge(t).ByHead("feat/a"); err != nil || found {
		t.Errorf("got %+v, %v, %v", got, found, err)
	}
}

func TestGetNamesTheBranchWithoutARequest(t *testing.T) {
	fakeGh(t, say(`[]`)...)
	_, err := newForge(t).Get("feat/gone")
	if err == nil || !strings.Contains(err.Error(), "feat/gone") {
		t.Errorf("err %v", err)
	}
}

func TestByHeadEncodesTheBranchAndKeepsOnlyIt(t *testing.T) {
	calls := fakeGh(t, say(array(pullJSON(9, "other", nil), pullJSON(3, "fix/#1+2", nil)))...)
	got, found, err := newForge(t).ByHead("fix/#1+2")
	if err != nil || !found || got.Number != 3 {
		t.Errorf("got %+v, %v, %v", got, found, err)
	}
	called(t, calls, get("/pulls?state=open&head={owner}:fix%2F%231%2B2&per_page=100&page=1"))
}

func TestByHeadFindsNothingWhenGitHubIgnoredTheFilter(t *testing.T) {
	fakeGh(t, say(array(pullJSON(9, "other", nil)))...)
	if got, found, err := newForge(t).ByHead("feat/a"); err != nil || found {
		t.Errorf("got %+v, %v, %v", got, found, err)
	}
}

func TestByBaseListsTheRequestsOfTheBaseForksIncluded(t *testing.T) {
	calls := fakeGh(t, say(array(
		pullJSON(9, "b", nil),
		fork(7, "c", map[string]any{"full_name": "someone/repo"}),
		fork(6, "d", nil),
		pullJSON(5, "e", nil),
	))...)
	got, err := newForge(t).ByBase("feat/a")
	if err != nil || !slices.Equal(numbers(got), []int{9, 7, 6, 5}) {
		t.Errorf("got %v, %v", numbers(got), err)
	}
	called(t, calls, get("/pulls?state=open&base=feat%2Fa&per_page=100&page=1"))
}

func TestAListIsReadToItsLastPage(t *testing.T) {
	first := make([]string, 100)
	for i := range first {
		first[i] = pullJSON(i+1, "b", nil)
	}
	calls := fakeGh(t, say(array(first...), array(pullJSON(101, "b", nil)))...)
	got, err := newForge(t).ByBase("main")
	if err != nil || len(got) != 101 || got[100].Number != 101 {
		t.Errorf("got %d, %v", len(got), err)
	}
	called(t, calls, get("/pulls?state=open&base=main&per_page=100&page=1"), get("/pulls?state=open&base=main&per_page=100&page=2"))
}

func TestWasHeadAnswersTheHighestNumberOfThisRepository(t *testing.T) {
	calls := fakeGh(t, say(array(
		pullJSON(3, "feat/a", nil), fork(9, "feat/a", nil), pullJSON(7, "feat/a", nil), pullJSON(5, "feat/a", nil),
	))...)
	got, found, err := newForge(t).WasHead("feat/a")
	if err != nil || !found || got.Number != 7 {
		t.Errorf("got %+v, %v, %v", got, found, err)
	}
	called(t, calls, get("/pulls?state=all&head={owner}:feat%2Fa&per_page=100&page=1"))
}

func TestWasHeadFindsNothingWhenOnlyForksMatch(t *testing.T) {
	fakeGh(t, say(array(fork(3, "feat/a", nil)))...)
	if _, found, err := newForge(t).WasHead("feat/a"); err != nil || found {
		t.Errorf("found %v, err %v", found, err)
	}
}

func TestDefaultIsTheDefaultBranchOfTheRepository(t *testing.T) {
	calls := fakeGh(t, say(`{"default_branch":"trunk"}`)...)
	got, err := newForge(t).Default()
	if err != nil || got != "trunk" {
		t.Errorf("got %q, %v", got, err)
	}
	called(t, calls, get(""))
}

func TestRetargetPatchesTheBase(t *testing.T) {
	calls := fakeGh(t, say(`{}`)...)
	if err := newForge(t).Retarget(4, "main"); err != nil {
		t.Fatal(err)
	}
	called(t, calls, "api -X PATCH "+repoPath+"/pulls/4 -f base=main")
}

func TestMergeWaitsForMergeabilityThenMergesTheCheckedCommit(t *testing.T) {
	calls := fakeGh(t, say(`{"mergeable":null}`, `{"mergeable":true}`, `{"merged":true}`)...)
	if err := newForge(t).Merge(4, "abc"); err != nil {
		t.Fatal(err)
	}
	called(t, calls, get("/pulls/4"), get("/pulls/4"), "api -X PUT "+repoPath+"/pulls/4/merge -f merge_method=merge -f sha=abc")
}

func TestMergeStopsOnAConflict(t *testing.T) {
	calls := fakeGh(t, say(`{"mergeable":false}`)...)
	if err := newForge(t).Merge(4, "abc"); err == nil || err.Error() != "conflicts with its base" {
		t.Errorf("err %v", err)
	}
	called(t, calls, get("/pulls/4"))
}

func TestMergeDoesNotOverrideTheRulesOfTheBranch(t *testing.T) {
	for state, want := range map[string]string{
		"blocked": "the base branch policy prohibits the merge",
		"behind":  "the head branch is not up to date with the base branch",
	} {
		t.Run(state, func(t *testing.T) {
			calls := fakeGh(t, say(`{"mergeable":true,"mergeable_state":"`+state+`"}`, `{"merged":true}`)...)
			if err := newForge(t).Merge(4, "abc"); err == nil || err.Error() != want {
				t.Errorf("err %v", err)
			}
			called(t, calls, get("/pulls/4"))
		})
	}
}

func TestMergeGoesOnWhenOnlyAnOptionalCheckFailed(t *testing.T) {
	calls := fakeGh(t, say(`{"mergeable":true,"mergeable_state":"unstable"}`, `{"merged":true}`)...)
	if err := newForge(t).Merge(4, "abc"); err != nil {
		t.Fatal(err)
	}
	called(t, calls, get("/pulls/4"), "api -X PUT "+repoPath+"/pulls/4/merge -f merge_method=merge -f sha=abc")
}

func TestMergeGivesUpWhenMergeabilityNeverComes(t *testing.T) {
	calls := fakeGh(t, say(`{"mergeable":null}`)...)
	err := NewForge(t.TempDir(), domain.Timing{}).Merge(4, "abc")
	if err == nil || !strings.Contains(err.Error(), "never said") {
		t.Errorf("err %v", err)
	}
	called(t, calls, get("/pulls/4"))
}

func TestARefusedMergeCarriesWhatGitHubSays(t *testing.T) {
	fakeGh(t, reply{out: `{"mergeable":true}`},
		reply{out: `{"message":"At least 1 approving review is required"}`, fail: "gh: At least 1 approving review is required (HTTP 405)\n"})
	err := newForge(t).Merge(4, "abc")
	if err == nil || !strings.Contains(err.Error(), "At least 1 approving review is required (HTTP 405)") {
		t.Errorf("err %v", err)
	}
}
