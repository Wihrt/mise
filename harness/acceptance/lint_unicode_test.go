package acceptance

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const uniSkill = "claude/skills/x/SKILL.md"

// [UNI-001]
func TestUNI001_InvisibleCharactersAreRefusedAndLocated(t *testing.T) {
	cases := []struct {
		name string
		char string
		code string
	}{
		{"zero width space", "\u200b", "U+200B"},
		{"right-to-left override", "\u202e", "U+202E"},
		{"left-to-right isolate", "\u2066", "U+2066"},
		{"BOM in the middle of the file", "\ufeff", "U+FEFF"},
		{"tag character", "\U000e0041", "U+E0041"},
		{"ZWJ between two letters", "\u200d", "U+200D"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// The character is the third one of the third line.
			dir := lntBuild(t, files{uniSkill: "# x\n\nab" + c.char + "cd\n"})
			code, out := run(t, dir, nil, harness, "lint", "unicode", "--root", dir)
			if code != 1 {
				t.Fatalf("exit %d, want 1:\n%s", code, out)
			}
			want := "lint:unicode: " + uniSkill + ":3:3: " + c.code
			if !strings.Contains(out, want) {
				t.Errorf("output does not contain %q:\n%s", want, out)
			}
		})
	}
}

// [UNI-002]
func TestUNI002_OrdinaryTextPasses(t *testing.T) {
	dir := lntBuild(t, files{
		uniSkill:                  "\ufeff# Été\n\nÀ très bientôt, ça va déjà mieux.\nEspace\u00a0insécable.\nEmojis \u2764\ufe0f \U0001f600 \U0001f468\u200d\U0001f469\u200d\U0001f467\n",
		"docs/notes.md":           "Texte : « à l'été ».\n",
		"claude/skills/x/bin.dat": "binary\x00\u200b\x00data",
	})
	code, stdout, stderr := runBoth(t, dir, nil, harness, "lint", "unicode", "--root", dir)
	if code != 0 || stdout != "" || stderr != "" {
		t.Fatalf("exit %d, stdout %q, stderr %q; want 0 and no output", code, stdout, stderr)
	}
}

// [UNI-003]
func TestUNI003_TheCheckIsWired(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for !exists(filepath.Join(root, "mise-tasks", "lint", "harness")) {
		parent := filepath.Dir(root)
		if parent == root {
			t.Fatal("repository root not found")
		}
		root = parent
	}
	task, err := os.ReadFile(filepath.Join(root, "mise-tasks", "lint", "unicode")) //nolint:gosec // G304: a file of this repository
	if err != nil {
		t.Fatalf("task file: %v", err)
	}
	if !strings.Contains(string(task), "harness lint unicode") {
		t.Errorf("mise-tasks/lint/unicode does not run `harness lint unicode`:\n%s", task)
	}
	cfg, err := os.ReadFile(filepath.Join(root, ".pre-commit-config.yaml")) //nolint:gosec // G304: a file of this repository
	if err != nil {
		t.Fatal(err)
	}
	_, hook, found := strings.Cut(string(cfg), "id: lint-unicode")
	if !found {
		t.Fatal("no prek hook lint-unicode")
	}
	hook, _, _ = strings.Cut(hook, "- id:")
	if !strings.Contains(hook, "entry: mise run lint:unicode") {
		t.Errorf("hook lint-unicode does not run `mise run lint:unicode`:\n%s", hook)
	}
	code, out := run(t, root, nil, "mise", "run", "lint:unicode")
	if code != 0 {
		t.Fatalf("%s", fmt.Sprintf("mise run lint:unicode exit %d:\n%s", code, out))
	}
}
