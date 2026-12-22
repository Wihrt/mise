package acceptance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	lntHarnessConfig = `[dotfiles]
"~/.claude/skills/s" = { source = "../claude/skills/s", mode = "symlink" }
"~/.claude/agents" = { source = "../claude/agents", mode = "symlink" }
`
	lntConfig = "[dotfiles]\n"
	lntSkill  = "---\nname: s\ndescription: Use when testing.\n---\n# s\n\n[ref](ref.md)\n"
	lntAgent  = "---\nname: a\ndescription: An agent.\nmodel: sonnet\n---\n# a\n\n[ref](../skills/s/ref.md)\n"
)

const lntSandbox = `"sandbox":{"enabled":true,"failIfUnavailable":true,"allowUnsandboxedCommands":false,"credentials":{"envVars":[{"name":"GITHUB_TOKEN","mode":"deny"},{"name":"GITLAB_TOKEN","mode":"deny"},{"name":"OAUTH_TOKEN","mode":"deny"},{"name":"VAULT_TOKEN","mode":"deny"},{"name":"RTK_ANTHROPIC_API_KEY","mode":"deny"}],"files":[{"path":"~/.config/gh","mode":"deny"},{"path":"~/.config/glab-cli","mode":"deny"},{"path":"~/.kube","mode":"deny"},{"path":"~/.config/fnox","mode":"deny"},{"path":"~/.ssh","mode":"deny"},{"path":"~/.aws","mode":"deny"},{"path":"~/.netrc","mode":"deny"},{"path":"~/.docker/config.json","mode":"deny"},{"path":"~/.claude/.credentials.json","mode":"deny"}]},"filesystem":{"allowWrite":["~/.local/state/mise/task-sources","~/.cache/agent"]}}`

func lntSettings(hook string) string {
	return `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"~/.local/bin/harness hook ` + hook + `"}]}],` +
		`"SessionStart":[{"hooks":[{"type":"command","command":"~/.local/bin/harness hook tooling-status"},{"type":"command","command":"~/.local/bin/harness hook agent-env"}]}]},` + lntSandbox + `}` + "\n"
}

// lntRepo is a conforming test repository shaped like this one.
func lntRepo() files {
	return files{
		"config.toml":              lntConfig,
		"conf.d/harness.toml":      lntHarnessConfig,
		"claude/skills/s/SKILL.md": lntSkill,
		"claude/skills/s/ref.md":   "ref\n",
		"claude/agents/a.md":       lntAgent,
		"claude/settings.json":     lntSettings("never-merge"),
		"mise-tasks/test/t":        "#!/usr/bin/env bash\nunset $(git rev-parse --local-env-vars)\n",
		"mise-tasks/mutation/m":    "#!/usr/bin/env bash\nunset $(git rev-parse --local-env-vars)\n",
	}
}

func lntBuild(t *testing.T, f files) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range f {
		write(t, filepath.Join(dir, name), content)
	}
	return dir
}

// [LNT-001]
func TestLNT001_ACompliantRepositoryPasses(t *testing.T) {
	dir := lntBuild(t, lntRepo())
	code, stdout, stderr := runBoth(t, dir, nil, harness, "lint", "claude", "--root", dir)
	if code != 0 || stdout != "" || stderr != "" {
		t.Fatalf("exit %d, stdout %q, stderr %q; want 0 and no output", code, stdout, stderr)
	}
}

// [LNT-002]
func TestLNT002_EachDefectIsNamed(t *testing.T) {
	cases := []struct {
		name  string
		patch files
		file  string
		words []string
	}{
		{"skill without a dotfiles entry", files{"claude/skills/new/SKILL.md": strings.ReplaceAll(lntSkill, "name: s", "name: new")},
			"", []string{"skill without a [dotfiles] entry: new"}},
		{"dotfiles source does not exist", files{"config.toml": lntConfig + `"~/.claude/x" = { source = "claude/ghost", mode = "symlink" }` + "\n"},
			"", []string{"[dotfiles] source does not exist: claude/ghost"}},
		{"SKILL.md without frontmatter", files{"claude/skills/s/SKILL.md": "# s\n"},
			"claude/skills/s/SKILL.md", nil},
		{"name different from the folder", files{"claude/skills/s/SKILL.md": strings.ReplaceAll(lntSkill, "name: s", "name: other")},
			"claude/skills/s/SKILL.md", nil},
		{"empty description", files{"claude/skills/s/SKILL.md": strings.ReplaceAll(lntSkill, "description: Use when testing.", "description:")},
			"claude/skills/s/SKILL.md", nil},
		{"agent with model opus", files{"claude/agents/a.md": strings.ReplaceAll(lntAgent, "model: sonnet", "model: opus")},
			"claude/agents/a.md", nil},
		{"broken relative link", files{"claude/skills/s/SKILL.md": lntSkill + "[gone](missing.md)\n"},
			"claude/skills/s/SKILL.md", nil},
		{"unknown hook", files{"claude/settings.json": lntSettings("no-such-hook")},
			"claude/settings.json", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := lntBuild(t, merge(lntRepo(), c.patch))
			code, out := run(t, dir, nil, harness, "lint", "claude", "--root", dir)
			if code != 1 {
				t.Fatalf("exit %d, want 1:\n%s", code, out)
			}
			prefix := "lint:claude: " + c.file
			if !hasLine(out, prefix, c.words...) {
				t.Fatalf("no line starting %q with %q:\n%s", prefix, c.words, out)
			}
		})
	}
}

// [SEP-004]
func TestSEP004_ASkillWithoutALinkInTheHarnessPartIsRefused(t *testing.T) {
	lint := func(dir string) (int, string) {
		return run(t, dir, nil, harness, "lint", "claude", "--root", dir)
	}
	unlinked := lntRepo()
	unlinked["claude/skills/new/SKILL.md"] = strings.ReplaceAll(lntSkill, "name: s", "name: new")
	dir := lntBuild(t, unlinked)
	code, out := lint(dir)
	if code != 1 || !hasLine(out, "lint:claude: conf.d/harness.toml", "skill without a [dotfiles] entry: new") {
		t.Fatalf("exit %d, want 1 naming the skill:\n%s", code, out)
	}

	linked := lntRepo()
	linked["claude/skills/new/SKILL.md"] = unlinked["claude/skills/new/SKILL.md"]
	linked["claude/skills/new/ref.md"] = "ref\n"
	linked["conf.d/harness.toml"] = lntHarnessConfig + `"~/.claude/skills/new" = { source = "../claude/skills/new", mode = "symlink" }` + "\n"
	dir = lntBuild(t, linked)
	if code, out := lint(dir); code != 0 {
		t.Fatalf("entry restored: exit %d, want 0:\n%s", code, out)
	}

	ghost := lntRepo()
	ghost["config.toml"] = lntConfig + `"~/.claude/x" = { source = "claude/ghost", mode = "symlink" }` + "\n"
	dir = lntBuild(t, ghost)
	code, out = lint(dir)
	if code != 1 || !hasLine(out, "lint:claude: config.toml", "[dotfiles] source does not exist: claude/ghost") {
		t.Fatalf("exit %d, want 1 naming the missing source:\n%s", code, out)
	}
}

// [LNT-003]
func TestLNT003_TheRepositoryPassesThroughTheLintTask(t *testing.T) {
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
	code, out := run(t, root, nil, "mise", "run", "lint:harness")
	if code != 0 {
		t.Fatalf("mise run lint:harness exit %d:\n%s", code, out)
	}
	if exists(filepath.Join(root, ".config", "lint-harness")) {
		t.Error(".config/lint-harness still exists")
	}
}
