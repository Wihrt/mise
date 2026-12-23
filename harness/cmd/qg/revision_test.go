package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ambiguousRepo holds a tag named like the remote branch the base names.
func ambiguousRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	gitIn(t, repo, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, "go.mod"), []byte("module m\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(repo, "internal"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "r.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitIn(t, repo, "add", "-A")
	gitIn(t, repo, "commit", "-q", "-m", "chore(x): base")
	gitIn(t, repo, "update-ref", "refs/remotes/origin/main", "HEAD")
	gitIn(t, repo, "tag", "origin/main")
	return repo
}

func TestEverySubcommandRefusesAnAmbiguousRevision(t *testing.T) {
	repo := ambiguousRepo(t)
	report := filepath.Join(repo, "r.json")
	for name, args := range map[string][]string{
		"run":             {"run", "--base", "origin/main"},
		"rules":           {"rules", "--base", "origin/main"},
		"rules head":      {"rules", "--base", "HEAD", "--head", "origin/main"},
		"gate complexity": {"gate", "complexity", "--base", "origin/main"},
		"gate bodies":     {"gate", "bodies", "--base", "origin/main"},
		"gate mutation":   {"gate", "mutation", "--report", report, "--base", "origin/main"},
		"gate tests":      {"gate", "tests", "--report", report, "--level", "full", "--base", "origin/main"},
		"criteria":        {"criteria", "--base", "origin/main"},
		"diagram":         {"diagram", "--base", "origin/main"},
	} {
		var stdout, stderr bytes.Buffer
		code := run(append(args, "--repo", repo), &stdout, &stderr, noEnv)
		out := stdout.String() + stderr.String()
		if code != 2 || !strings.Contains(out, "origin/main is ambiguous: refs/tags/origin/main, refs/remotes/origin/main") {
			t.Errorf("%s: exit %d:\n%s", name, code, out)
		}
	}
}
