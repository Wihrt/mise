package app

import (
	"strings"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain"
)

func TestNeverMergeAsksForMergeStack(t *testing.T) {
	p := NewNeverMerge(fieldsParser{}, fakeRepo{def: "main", cur: "feat"})
	cases := map[string]domain.Verdict{
		"harness merge-stack 14":                            domain.Ask,
		"/home/u/.local/bin/harness merge-stack feat/top":   domain.Ask,
		"harness merge-stack --validate check 14":           domain.Ask,
		"harness merge-stack --dry-run 14":                  domain.Allow,
		"harness merge-stack --help":                        domain.Allow,
		"harness hook never-merge":                          domain.Allow,
		"gh pr merge 14":                                    domain.Deny,
		"harness merge-stack --dry-run 14 ; gh pr merge 14": domain.Deny,
	}
	for command, want := range cases {
		got := p.Evaluate(domain.Request{Tool: "Bash", Command: command, Cwd: "/r"})
		if got.Verdict != want {
			t.Errorf("%q: verdict %v, want %v", command, got.Verdict, want)
		}
		if want == domain.Ask && !strings.Contains(got.Reason, "this stack only") {
			t.Errorf("%q: reason %q", command, got.Reason)
		}
	}
}

func TestNeverMergeForgeAPI(t *testing.T) {
	p := NewNeverMerge(fieldsParser{}, fakeRepo{def: "main", cur: "feat"})
	cases := map[string]domain.Verdict{
		"glab api -X PUT projects/1/merge_requests/2/merge":                               domain.Deny,
		"glab api --method PUT projects/1/merge_requests/2/merge":                         domain.Deny,
		"glab api --method=put projects/1/merge_requests/2/merge":                         domain.Deny,
		"glab api -XPUT projects/1/merge_requests/2/merge":                                domain.Deny,
		"glab api projects/1/merge_requests/2/merge":                                      domain.Deny,
		"glab api /projects/1/merge_requests/2/merge":                                     domain.Deny,
		"glab api -X PUT projects/1/merge_requests/2/merge?squash=true":                   domain.Deny,
		"glab api -f merge_when_pipeline_succeeds=true projects/1/merge_requests/2/merge": domain.Deny,
		"glab api -R o/r -X PUT projects/1/merge_requests/2/merge":                        domain.Deny,
		"glab api -X GET -X PUT projects/1/merge_requests/2/merge":                        domain.Deny,
		"glab api -X GET projects/1/merge_requests/2/merge":                               domain.Allow,
		"glab api -X get projects/1/merge_requests/2/merge":                               domain.Allow,
		"glab api -XGET projects/1/merge_requests/2/merge":                                domain.Allow,
		"glab api --method GET projects/1/merge_requests/2/merge":                         domain.Allow,
		"glab api --method=GET projects/1/merge_requests/2/merge":                         domain.Allow,
		"glab api projects/1/merge_requests/2":                                            domain.Allow,
		"glab api projects/1/merge_requests/2/merge/extra":                                domain.Allow,
		"glab api projects/1/merge_requests/2/merges":                                     domain.Allow,
		"glab api -X PUT projects/1/merge_requests/2/notes":                               domain.Allow,
		"glab api projects/1/pulls/2/merge":                                               domain.Allow,
		"glab api --help":                                                                 domain.Allow,
		"glab api -h":                                                                     domain.Allow,
		"glab api":                                                                        domain.Allow,
		"glab mr view 2":                                                                  domain.Allow,
		"gh api -X PUT repos/o/r/pulls/1/merge":                                           domain.Deny,
		"gh api repos/o/r/pulls/1/merge -f merge_method=squash":                           domain.Deny,
		"gh api -H Accept:x -X PUT repos/o/r/pulls/1/merge":                               domain.Deny,
		"gh api repos/o/r/pulls/1/merges":                                                 domain.Allow,
		"gh api repos/o/r/pulls/1/merge/extra":                                            domain.Allow,
		"gh api -X GET repos/o/r/pulls/1/merge -f x=y":                                    domain.Allow,
		"gh api repos/o/r/pulls/1":                                                        domain.Allow,
		"gh api repos/o/r/merge_requests/1/merge":                                         domain.Allow,
		"gh api --help": domain.Allow,
		"gh pr view 1 ; glab api -X PUT projects/1/merge_requests/2/merge": domain.Deny,
		"sudo gh api -X PUT repos/o/r/pulls/1/merge":                       domain.Deny,
	}
	for command, want := range cases {
		got := p.Evaluate(domain.Request{Tool: "Bash", Command: command, Cwd: "/r"})
		if got.Verdict != want {
			t.Errorf("%q: verdict %v, want %v", command, got.Verdict, want)
		}
	}
}

func TestNeverMergeForgeAPIReasonNamesTheForge(t *testing.T) {
	p := NewNeverMerge(fieldsParser{}, fakeRepo{def: "main", cur: "feat"})
	for command, want := range map[string]string{
		"gh api -X PUT repos/o/r/pulls/1/merge":             "gh pr merge is blocked",
		"glab api -X PUT projects/1/merge_requests/2/merge": "glab mr merge is blocked",
	} {
		got := p.Evaluate(domain.Request{Tool: "Bash", Command: command, Cwd: "/r"})
		if !strings.Contains(got.Reason, want) || !strings.Contains(got.Reason, "harness merge-stack") {
			t.Errorf("%q: reason %q", command, got.Reason)
		}
	}
}

func TestNeverMergeForgeGraphQL(t *testing.T) {
	p := NewNeverMerge(fieldsParser{}, fakeRepo{def: "main", cur: "feat"})
	cases := map[string]domain.Verdict{
		"gh api graphql -f query=mutation{mergePullRequest(input:{})}":           domain.Deny,
		"gh api graphql -F query=mutation{enablePullRequestAutoMerge(input:{})}": domain.Deny,
		"gh api graphql --raw-field query=mutation{mergePullRequest(input:{})}":  domain.Deny,
		"gh api graphql --field query=mutation{mergePullRequest(input:{})}":      domain.Deny,
		"gh api graphql -f query={viewer{login}}":                                domain.Allow,
		"gh api graphql -f query=@file.graphql":                                  domain.Allow,
		"gh api graphql -f other=mergePullRequest -f query={viewer{login}}":      domain.Allow,
		"gh api graphql -f query=mutation{notmergePullRequestx(input:{})}":       domain.Allow,
		"glab api graphql -f query=mutation{mergeRequestAccept(input:{})}":       domain.Deny,
		"glab api graphql -f query=mutation{mergePullRequest(input:{})}":         domain.Allow,
		"gh api graphql -f query=mutation{mergeRequestAccept(input:{})}":         domain.Allow,
	}
	for command, want := range cases {
		got := p.Evaluate(domain.Request{Tool: "Bash", Command: command, Cwd: "/r"})
		if got.Verdict != want {
			t.Errorf("%q: got %v, want %v", command, got.Verdict, want)
		}
	}
}
