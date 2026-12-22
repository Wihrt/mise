package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func factoryGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.CommandContext(context.Background(), "git", append([]string{"-C", dir, "-c", "user.email=a@b", "-c", "user.name=a"}, args...)...).CombinedOutput() //nolint:gosec // G204: fixed test arguments
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func factoryVerb(dir, verb string) (int, string) {
	var out bytes.Buffer
	code := runFactory([]string{verb, "--repo", dir}, &out, &out)
	return code, out.String()
}

func TestRunFactoryVerdicts(t *testing.T) {
	dir := criteriaRepo(t, map[string]string{"README.md": "base"})
	factoryGit(t, dir, "config", "factory.base", factoryGit(t, dir, "rev-parse", "HEAD"))
	factoryGit(t, dir, "config", "factory.spec", "specs/2026-12-21-poc-fabro-design.md")
	factoryGit(t, dir, "config", "factory.tree", factoryGit(t, dir, "rev-parse", "HEAD^{tree}"))
	if code, out := factoryVerb(dir, "branch"); code != 0 || out != "factory/poc-fabro\n" {
		t.Errorf("branch: %d %q", code, out)
	}
	if code, out := factoryVerb(dir, "review-clean"); code != 0 || out != "CLEAN\n" {
		t.Errorf("review-clean: %d %q", code, out)
	}
	for _, verb := range []string{"plan-ready", "next", "done"} {
		if code, out := factoryVerb(dir, verb); code != 2 || !strings.HasPrefix(out, "ERROR ") {
			t.Errorf("%s without a plan: %d %q", verb, code, out)
		}
	}
	plan := filepath.Join(dir, "docs", "superpowers", "plans", "p.md")
	if err := os.MkdirAll(filepath.Dir(plan), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plan, []byte("### Task 1: a\n\n**Slug** `one`\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	factoryGit(t, dir, "add", ".")
	factoryGit(t, dir, "commit", "-q", "-m", "docs: plan")
	if code, out := factoryVerb(dir, "plan-ready"); code != 0 || out != "READY docs/superpowers/plans/p.md\n" {
		t.Errorf("plan-ready: %d %q", code, out)
	}
	if code, out := factoryVerb(dir, "next"); code != 0 || out != "NEXT one\n" {
		t.Errorf("next: %d %q", code, out)
	}
	if code, out := factoryVerb(dir, "done"); code != 1 || out != "REMAINING one\n" {
		t.Errorf("done: %d %q", code, out)
	}
	if code, out := factoryVerb(dir, "review-clean"); code != 1 || !strings.HasPrefix(out, "WRITTEN ") {
		t.Errorf("review-clean after a commit: %d %q", code, out)
	}
	factoryGit(t, dir, "commit", "-q", "--allow-empty", "-m", "feat(one): x")
	if code, out := factoryVerb(dir, "next"); code != 1 || out != "DONE\n" {
		t.Errorf("next when delivered: %d %q", code, out)
	}
	if code, out := factoryVerb(dir, "done"); code != 0 || out != "DONE\n" {
		t.Errorf("done when delivered: %d %q", code, out)
	}
}

func TestRunFactoryDelivered(t *testing.T) {
	dir := criteriaRepo(t, map[string]string{"README.md": "base"})
	if code, out := factoryVerb(dir, "delivered"); code != 2 || !strings.HasPrefix(out, "ERROR ") {
		t.Errorf("without factory-current: %d %q", code, out)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "factory-current"), []byte("one\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	factoryGit(t, dir, "commit", "-q", "--allow-empty", "-m", "test(one): acceptance")
	if code, out := factoryVerb(dir, "delivered"); code != 1 || !strings.HasPrefix(out, "PENDING ") {
		t.Errorf("acceptance last: %d %q", code, out)
	}
	factoryGit(t, dir, "commit", "-q", "--allow-empty", "-m", "feat(one): x")
	if code, out := factoryVerb(dir, "delivered"); code != 0 || out != "DELIVERED\n" {
		t.Errorf("delivered: %d %q", code, out)
	}
}

func TestRunFactoryMissingKey(t *testing.T) {
	dir := criteriaRepo(t, map[string]string{"README.md": "base"})
	for verb, key := range map[string]string{"branch": "factory.spec", "review-clean": "factory.tree", "next": "factory.base"} {
		if code, out := factoryVerb(dir, verb); code != 2 || !strings.Contains(out, "ERROR ") || !strings.Contains(out, key) {
			t.Errorf("%s: %d %q", verb, code, out)
		}
	}
}

func TestRunFactoryUsage(t *testing.T) {
	var out bytes.Buffer
	for name, args := range map[string][]string{"no verb": {}, "unknown verb": {"nope"}, "bad flag": {"branch", "--nope"}} {
		if code := runFactory(args, &out, &out); code != 2 {
			t.Errorf("%s: code = %d", name, code)
		}
	}
}

func factoryVerbWith(dir, verb, stdin string) (int, string) {
	factoryStdin = strings.NewReader(stdin)
	defer func() { factoryStdin = os.Stdin }()
	return factoryVerb(dir, verb)
}

func TestRunFactoryReview(t *testing.T) {
	dir := criteriaRepo(t, map[string]string{"README.md": "base"})
	base := factoryGit(t, dir, "rev-parse", "HEAD")
	factoryGit(t, dir, "config", "factory.base", base)
	if err := os.WriteFile(filepath.Join(dir, ".git", "factory-current"), []byte("one\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out := factoryVerb(dir, "task-base"); code != 2 || !strings.HasPrefix(out, "ERROR ") {
		t.Errorf("task-base without acceptance commit: %d %q", code, out)
	}
	factoryGit(t, dir, "commit", "-q", "--allow-empty", "-m", "test(one): acceptance")
	if code, out := factoryVerb(dir, "task-base"); code != 0 || out != base+"\n" {
		t.Errorf("task-base: %d %q", code, out)
	}
	if code, out := factoryVerb(dir, "feedback"); code != 0 || out != "NONE\n" {
		t.Errorf("feedback: %d %q", code, out)
	}
	if code, out := factoryVerbWith(dir, "review-verdict", ""); code != 2 || !strings.HasPrefix(out, "ERROR ") {
		t.Errorf("empty answer: %d %q", code, out)
	}
	if code, out := factoryVerbWith(dir, "review-verdict", "ecart\nREVUE KO\n"); code != 1 || out != "REJECTED 1\n" {
		t.Errorf("refusal: %d %q", code, out)
	}
	if code, out := factoryVerb(dir, "feedback"); code != 0 || out != "ecart\nREVUE KO\n" {
		t.Errorf("feedback after the refusal: %d %q", code, out)
	}
	if code, out := factoryVerb(dir, "review-budget"); code != 0 || out != "REMAINING 2\n" {
		t.Errorf("budget: %d %q", code, out)
	}
	if code, out := factoryVerbWith(dir, "review-verdict", "REVUE OK\n"); code != 0 || out != "APPROVED\n" {
		t.Errorf("approval: %d %q", code, out)
	}
	for range 3 {
		factoryVerbWith(dir, "review-verdict", "ko")
	}
	if code, out := factoryVerb(dir, "review-budget"); code != 1 || out != "EXHAUSTED\n" {
		t.Errorf("exhausted budget: %d %q", code, out)
	}
}

func TestRunFactoryInstruct(t *testing.T) {
	dir := criteriaRepo(t, map[string]string{"README.md": "base"})
	run := func(letter, stdin string) (int, string) {
		factoryStdin = strings.NewReader(stdin)
		defer func() { factoryStdin = os.Stdin }()
		var out bytes.Buffer
		code := runFactory([]string{"instruct", "--for", letter, "--repo", dir}, &out, &out)
		return code, out.String()
	}
	if code, out := run("A", "I: autre"); code != 1 || out != "OTHER\n" {
		t.Errorf("other letter: %d %q", code, out)
	}
	if code, out := run("A", "A:  corrige \n"); code != 0 || out != "INSTRUCTED\n" {
		t.Errorf("instruction: %d %q", code, out)
	}
	if code, out := factoryVerb(dir, "feedback"); code != 0 || out != "corrige\n" {
		t.Errorf("feedback: %d %q", code, out)
	}
}
