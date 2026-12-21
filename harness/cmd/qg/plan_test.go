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

func TestRunPlanNextExitCodes(t *testing.T) {
	dir := criteriaRepo(t, map[string]string{"plan.md": "### Task 1: a\n\n**Slug** `one`\n"})
	plan := filepath.Join(dir, "plan.md")
	var out bytes.Buffer
	if code := runPlan([]string{"next", "--plan", plan, "--base", "HEAD", "--repo", dir}, &out, &out); code != 0 || out.String() != "NEXT one\n" {
		t.Errorf("code = %d, output = %q", code, out.String())
	}
	if err := os.WriteFile(filepath.Join(dir, "x"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "."}, {"-c", "user.email=a@b", "-c", "user.name=a", "commit", "-q", "-m", "feat(one): x"}} {
		if o, err := exec.CommandContext(context.Background(), "git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil { //nolint:gosec // G204: fixed test arguments
			t.Fatalf("git %v: %v\n%s", args, err, o)
		}
	}
	out.Reset()
	if code := runPlan([]string{"next", "--plan", plan, "--base", "HEAD~1", "--repo", dir}, &out, &out); code != 1 || out.String() != "DONE\n" {
		t.Errorf("code = %d, output = %q", code, out.String())
	}
	for name, args := range map[string][]string{
		"no subcommand": {},
		"other":         {"last"},
		"bad flag":      {"next", "--nope"},
		"no plan":       {"next", "--base", "HEAD", "--repo", dir},
		"no base":       {"next", "--plan", plan, "--repo", dir},
		"unknown base":  {"next", "--plan", plan, "--base", "nope", "--repo", dir},
		"missing plan":  {"next", "--plan", plan + "x", "--base", "HEAD", "--repo", dir},
	} {
		out.Reset()
		if code := runPlan(args, &out, &out); code != 2 {
			t.Errorf("%s: code = %d, output = %q", name, code, out.String())
		}
	}
	out.Reset()
	runPlan([]string{"next", "--plan", plan, "--repo", dir}, &out, &out)
	if !strings.HasPrefix(out.String(), "ERROR ") {
		t.Errorf("output = %q", out.String())
	}
}
