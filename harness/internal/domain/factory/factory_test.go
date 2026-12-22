package factory

import (
	"strings"
	"testing"
)

func TestBranch(t *testing.T) {
	for spec, want := range map[string]string{
		"docs/superpowers/specs/2026-12-21-poc-fabro-design.md": "factory/poc-fabro",
		"essai.md":                       "factory/essai",
		"specs/2026-12-21-essai.md":      "factory/essai",
		"specs/essai-design.md":          "factory/essai",
		"specs/12-21-essai-design.md":    "factory/12-21-essai",
		"specs/2026-12-21-a-design-b.md": "factory/a-design-b",
	} {
		if got := Branch(spec); got != want {
			t.Errorf("Branch(%q) = %q, want %q", spec, got, want)
		}
	}
}

func TestDelivered(t *testing.T) {
	if got := Delivered("", "feat(a): x", "a"); got != "" {
		t.Errorf("delivered = %q", got)
	}
	if got := Delivered(" M f", "feat(a): x", "a"); got != "the working tree is not clean" {
		t.Errorf("status = %q", got)
	}
	if got := Delivered("", "test(a): acceptance", "a"); got != "the last commit is the acceptance commit" {
		t.Errorf("acceptance = %q", got)
	}
	if got := Delivered("", "test(a): acceptance", "b"); got != "" {
		t.Errorf("other slug = %q", got)
	}
}

func TestReview(t *testing.T) {
	if got := Review("t", "t", ""); got != "" {
		t.Errorf("clean = %q", got)
	}
	if got := Review("u", "t", ""); got != "the tree of HEAD changed" {
		t.Errorf("tree = %q", got)
	}
	if got := Review("t", "t", " M a"); got != "the working tree is not clean" {
		t.Errorf("status = %q", got)
	}
}

func TestTaskBase(t *testing.T) {
	commits := []Commit{
		{"c1", "c0", "feat(alpha): x"},
		{"c2", "c1", "test(beta): acceptance"},
		{"c3", "c2", "feat(beta): x"},
		{"c4", "c3", "test(beta): acceptance"},
	}
	if got, ok := TaskBase(commits, "beta"); !ok || got != "c1" {
		t.Errorf("TaskBase(beta) = %q, %v, want c1", got, ok)
	}
	if got, ok := TaskBase(commits, "alpha"); ok || got != "" {
		t.Errorf("TaskBase(alpha) = %q, %v, want none", got, ok)
	}
}

func TestApproved(t *testing.T) {
	for answer, want := range map[string]bool{
		"ok\nREVUE OK\n":              true,
		"ok\nREVUE OK":                true,
		"ok\n  REVUE OK  \n\n\n":      true,
		"REVUE OK\necart\nREVUE KO\n": false,
		"REVUE KO\nREVUE OK ?\n":      false,
		"[task_review] rc=0 REVUE OK": true,
		"tout va bien\n":              false,
	} {
		if got := Approved(answer); got != want {
			t.Errorf("Approved(%q) = %v, want %v", answer, got, want)
		}
	}
}

func TestRejections(t *testing.T) {
	for name, tc := range map[string]struct {
		record, slug string
		want         int
	}{
		"same task":  {"alpha 2\n", "alpha", 2},
		"other task": {"alpha 2\n", "beta", 0},
		"no record":  {"", "alpha", 0},
	} {
		if got := Rejections(tc.record, tc.slug); got != tc.want {
			t.Errorf("%s: Rejections = %d, want %d", name, got, tc.want)
		}
	}
	if got := Record("alpha", 3); got != "alpha 3\n" {
		t.Errorf("Record = %q", got)
	}
}

func TestInstruction(t *testing.T) {
	for name, tc := range map[string]struct {
		letter, text, want string
		ok                 bool
	}{
		"expected letter":  {"A", "A:  corrige PSS-005 \n", "corrige PSS-005", true},
		"other letter":     {"A", "I: reprends le gabarit", "", false},
		"nothing after":    {"A", "A:  ", "", false},
		"no colon":         {"A", "A corrige", "", false},
		"letter not first": {"A", "je dis A: non", "", false},
	} {
		got, ok := Instruction(tc.letter, tc.text)
		if got != tc.want || ok != tc.ok {
			t.Errorf("%s: Instruction = %q, %v, want %q, %v", name, got, ok, tc.want, tc.ok)
		}
	}
}

func TestStack(t *testing.T) {
	commits := []Commit{
		{Sha: "p", Subject: "docs(plan): plan"},
		{Sha: "a1", Subject: "test(a): acceptance"},
		{Sha: "a2", Subject: "feat(a): un"},
		{Sha: "a3", Subject: "test(a): acceptance"},
		{Sha: "a4", Subject: "feat(a): reprise"},
		{Sha: "b1", Subject: "test(b): acceptance"},
		{Sha: "b2", Subject: "fix(b): deux"},
	}
	got, err := Stack([]string{"a", "b"}, commits, "factory/x", "main")
	want := []Slice{
		{Branch: "factory/x-a", Base: "main", Sha: "a4", Title: "feat(a): un"},
		{Branch: "factory/x-b", Base: "factory/x-a", Sha: "b2", Title: "fix(b): deux"},
	}
	if err != nil || len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("Stack = %+v, %v; want %+v", got, err, want)
	}
	for name, c := range map[string][]string{"no tests": {"a", "c"}, "wrong order": {"b", "a"}} {
		if got, err := Stack(c, commits, "factory/x", "main"); err == nil || got != nil {
			t.Errorf("%s: %+v, %v; want an error", name, got, err)
		}
	}
	if _, err := Stack([]string{"a", "b"}, commits[:6], "factory/x", "main"); err == nil || !strings.Contains(err.Error(), "task b has no commit") {
		t.Errorf("not delivered: %v", err)
	}
	got, err = Stack([]string{"a"}, commits[1:3], "factory/x", "main")
	if err != nil || len(got) != 1 || got[0] != (Slice{Branch: "factory/x-a", Base: "main", Sha: "a2", Title: "feat(a): un"}) {
		t.Errorf("no commit before the tests: %+v, %v", got, err)
	}
	if got, err := Stack([]string{"a", "a"}, commits, "factory/x", "main"); err == nil {
		t.Errorf("same task twice: %+v; want an error", got)
	}
}
