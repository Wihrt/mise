package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHookNamesMatchPolicy(t *testing.T) {
	for _, name := range hookNames {
		if name == "tooling-status" {
			continue // not a policy: run answers it directly
		}
		if policy(name, "", func(string) string { return "" }) == nil {
			t.Errorf("hook %q has no policy", name)
		}
	}
}

func lintRoot(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestRunLintExitCodes(t *testing.T) {
	clean := lintRoot(t, map[string]string{"config.toml": "[dotfiles]\n", "conf.d/harness.toml": "[dotfiles]\n"})
	broken := lintRoot(t, map[string]string{
		"config.toml":          "[dotfiles]\n\"~/x\" = { source = \"ghost\" }\n",
		"conf.d/harness.toml":  "[dotfiles]\n",
		"claude/settings.json": `{"hooks":{"PreToolUse":[{"hooks":[{"command":"~/.local/bin/harness hook nope"}]}]}}`,
	})
	zwsp := lintRoot(t, map[string]string{"docs/a.md": "a\u200bb\n", "docs/b.md": "ok\n"})
	cases := []struct {
		name       string
		args       []string
		code       int
		stdout     string
		stderrHas  string
		stdoutLine []string
	}{
		{"clean", []string{"claude", "--root", clean}, 0, "", "", nil},
		{"problems", []string{"claude", "--root", broken}, 1, "", "",
			[]string{"lint:claude: config.toml: [dotfiles] source does not exist: ghost", "lint:claude: claude/settings.json: unknown hook: nope"}},
		{"unicode problem", []string{"unicode", "--root", zwsp}, 1, "", "",
			[]string{"lint:unicode: docs/a.md:1:2: U+200B ZERO WIDTH SPACE"}},
		{"unicode explicit clean path", []string{"unicode", "--root", zwsp, "docs/b.md"}, 0, "", "", nil},
		{"unicode without flag", []string{"unicode"}, 0, "", "", nil},
		{"unknown subcommand", []string{"nope"}, 2, "", "usage:", nil},
		{"no subcommand", nil, 2, "", "usage:", nil},
		{"bad flag", []string{"claude", "--bogus"}, 2, "", "usage:", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := runLint(c.args, &stdout, &stderr, os.Getenv)
			if code != c.code {
				t.Errorf("exit %d, want %d", code, c.code)
			}
			if want := strings.Join(c.stdoutLine, "\n"); strings.TrimSpace(stdout.String()) != want {
				t.Errorf("stdout %q, want %q", stdout.String(), want)
			}
			if !strings.Contains(stderr.String(), c.stderrHas) {
				t.Errorf("stderr %q lacks %q", stderr.String(), c.stderrHas)
			}
		})
	}
}

func TestLintBarrier(t *testing.T) {
	dir := t.TempDir()
	policy := func(name, hosts string) string {
		path := filepath.Join(dir, name)
		body := "[network]\nhosts = [" + hosts + "]\n[filesystem]\nread = []\nwrite = []\n[sockets]\ndocker = false\n"
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	ok, weak := policy("ok.toml", `"github.com"`), policy("weak.toml", `"*"`)
	cases := []struct {
		name       string
		path       string
		code       int
		stdoutLine string
		stderrHas  string
	}{
		{"conforming", ok, 0, "", ""},
		{"weakened", weak, 1, `lint:barrier: ` + weak + `: network.hosts opens every host: "*"`, ""},
		{"unreadable", filepath.Join(dir, "missing.toml"), 2, "", "harness:"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := runLint([]string{"barrier", "--policy", c.path}, &stdout, &stderr, func(string) string { return "/h" })
			if code != c.code {
				t.Errorf("exit %d, want %d", code, c.code)
			}
			if got := strings.TrimSpace(stdout.String()); got != c.stdoutLine {
				t.Errorf("stdout %q, want %q", got, c.stdoutLine)
			}
			if !strings.Contains(stderr.String(), c.stderrHas) {
				t.Errorf("stderr %q lacks %q", stderr.String(), c.stderrHas)
			}
		})
	}
}
