package lint

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Wihrt/mise/harness/internal/domain"
)

const (
	harnessConf = `[dotfiles]
"~/.claude/skills/s" = { source = "../claude/skills/s", mode = "symlink" }
"~/.claude/agents" = { source = "../claude/agents", mode = "symlink" }
`
	config   = "[dotfiles]\n"
	skill    = "---\nname: s\ndescription: Use when testing.\n---\n# s\n\n[ref](ref.md#top) [web](https://x.io) [up](#top) [mail](mailto:a@b.c)\n"
	agent    = "---\nname: a\ndescription: An agent.\nmodel: sonnet\n---\n# a\n\n[ref](../skills/s/ref.md)\n"
	sandbox  = `"sandbox":{"enabled":true,"failIfUnavailable":true,"allowUnsandboxedCommands":false,"credentials":{"envVars":[{"name":"GITHUB_TOKEN","mode":"deny"},{"name":"GITLAB_TOKEN","mode":"deny"},{"name":"OAUTH_TOKEN","mode":"deny"},{"name":"VAULT_TOKEN","mode":"deny"},{"name":"RTK_ANTHROPIC_API_KEY","mode":"deny"}],"files":[{"path":"~/.config/gh","mode":"deny"},{"path":"~/.config/glab-cli","mode":"deny"},{"path":"~/.kube","mode":"deny"},{"path":"~/.config/fnox","mode":"deny"},{"path":"~/.ssh","mode":"deny"},{"path":"~/.aws","mode":"deny"},{"path":"~/.netrc","mode":"deny"},{"path":"~/.docker/config.json","mode":"deny"},{"path":"~/.claude/.credentials.json","mode":"deny"}]}}`
	settings = `{` + sandbox + `,"hooks":{"PreToolUse":[{"hooks":[{"type":"command","command":"~/.local/bin/harness hook never-merge"},{"type":"command","command":"echo hi"}]}],"SessionStart":[{"hooks":[{"type":"command","command":"~/.local/bin/harness hook agent-env"}]}]}}`
	unset    = "#!/usr/bin/env bash\nunset $(git rev-parse --local-env-vars)\n"
)

func repo() fstest.MapFS {
	return fstest.MapFS{
		"config.toml":              {Data: []byte(config)},
		"conf.d/harness.toml":      {Data: []byte(harnessConf)},
		"claude/skills/s/SKILL.md": {Data: []byte(skill)},
		"claude/skills/s/ref.md":   {Data: []byte("ref\n")},
		"claude/agents/a.md":       {Data: []byte(agent)},
		"claude/agents/notes.txt":  {Data: []byte("not an agent")},
		"claude/settings.json":     {Data: []byte(settings)},
		"mise-tasks/test/t":        {Data: []byte(unset)},
		"mise-tasks/mutation/m":    {Data: []byte(unset)},
	}
}

func texts(ps []domain.Problem) []string {
	var out []string
	for _, p := range ps {
		out = append(out, p.File+": "+p.Text)
	}
	return out
}

func TestClaudeCleanRepo(t *testing.T) {
	if got := Claude(repo(), []string{"never-merge", "agent-env"}); len(got) != 0 {
		t.Errorf("unexpected problems: %v", texts(got))
	}
}

func TestClaudeEachDefect(t *testing.T) {
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	cases := []struct {
		name  string
		patch map[string]*fstest.MapFile
		want  string
	}{
		{"skill without entry", map[string]*fstest.MapFile{"claude/skills/new/SKILL.md": file(strings.ReplaceAll(skill, "name: s", "name: new"))},
			"conf.d/harness.toml: skill without a [dotfiles] entry: new"},
		{"entry with another source", map[string]*fstest.MapFile{"conf.d/harness.toml": file(strings.ReplaceAll(harnessConf, `source = "../claude/skills/s"`, `source = "../claude/agents"`))},
			"conf.d/harness.toml: skill without a [dotfiles] entry: s"},
		{"entry without the ../ prefix", map[string]*fstest.MapFile{"conf.d/harness.toml": file(strings.ReplaceAll(harnessConf, `source = "../claude/skills/s"`, `source = "claude/skills/s"`))},
			"conf.d/harness.toml: skill without a [dotfiles] entry: s"},
		{"entry only in config.toml", map[string]*fstest.MapFile{
			"conf.d/harness.toml": file("[dotfiles]\n"),
			"config.toml":         file(`[dotfiles]` + "\n" + `"~/.claude/skills/s" = { source = "claude/skills/s" }` + "\n")},
			"conf.d/harness.toml: skill without a [dotfiles] entry: s"},
		{"missing source in harness", map[string]*fstest.MapFile{"conf.d/harness.toml": file(harnessConf + `"~/x" = { source = "../claude/ghost" }` + "\n")},
			"conf.d/harness.toml: [dotfiles] source does not exist: ../claude/ghost"},
		{"missing source in config", map[string]*fstest.MapFile{"config.toml": file(config + `"~/x" = { source = "claude/ghost" }` + "\n")},
			"config.toml: [dotfiles] source does not exist: claude/ghost"},
		{"invalid harness config", map[string]*fstest.MapFile{"conf.d/harness.toml": file("[dotfiles\n")},
			"conf.d/harness.toml: toml: "},
		{"no harness config", map[string]*fstest.MapFile{"conf.d/harness.toml": nil},
			"conf.d/harness.toml: open conf.d/harness.toml: file does not exist"},
		{"invalid config", map[string]*fstest.MapFile{"config.toml": file("[dotfiles\n")},
			"config.toml: toml: "},
		{"test task without unset", map[string]*fstest.MapFile{"mise-tasks/test/t": file("#!/usr/bin/env bash\n")},
			"mise-tasks/test/t: test task without the git env unset: mise-tasks/test/t"},
		{"mutation task without unset", map[string]*fstest.MapFile{"mise-tasks/mutation/m": file("# unset $(git rev-parse --local-env-vars) \n")},
			"mise-tasks/mutation/m: test task without the git env unset: mise-tasks/mutation/m"},
		{"skill without frontmatter", map[string]*fstest.MapFile{"claude/skills/s/SKILL.md": file("# s\n")},
			"claude/skills/s/SKILL.md: no frontmatter"},
		{"skill name", map[string]*fstest.MapFile{"claude/skills/s/SKILL.md": file(strings.ReplaceAll(skill, "name: s", "name: other"))},
			`claude/skills/s/SKILL.md: name "other" differs from directory "s"`},
		{"skill description", map[string]*fstest.MapFile{"claude/skills/s/SKILL.md": file(strings.ReplaceAll(skill, "description: Use when testing.", "description:"))},
			"claude/skills/s/SKILL.md: empty description"},
		{"agent without frontmatter", map[string]*fstest.MapFile{"claude/agents/a.md": file("# a\n")},
			"claude/agents/a.md: no frontmatter"},
		{"agent name", map[string]*fstest.MapFile{"claude/agents/a.md": file(strings.ReplaceAll(agent, "name: a", "name: b"))},
			`claude/agents/a.md: name "b" differs from file "a"`},
		{"agent description", map[string]*fstest.MapFile{"claude/agents/a.md": file(strings.ReplaceAll(agent, "description: An agent.", "description:"))},
			"claude/agents/a.md: empty description"},
		{"agent model", map[string]*fstest.MapFile{"claude/agents/a.md": file(strings.ReplaceAll(agent, "sonnet", "opus"))},
			`claude/agents/a.md: model "opus" is not sonnet or haiku`},
		{"broken link", map[string]*fstest.MapFile{"claude/skills/s/SKILL.md": file(skill + "[gone](missing.md#x)\n")},
			"claude/skills/s/SKILL.md: broken link: missing.md#x"},
		{"unknown hook", map[string]*fstest.MapFile{"claude/settings.json": file(strings.ReplaceAll(settings, "never-merge", "nope"))},
			"claude/settings.json: unknown hook: nope"},
		{"invalid settings", map[string]*fstest.MapFile{"claude/settings.json": file("{")},
			"claude/settings.json: unexpected end of JSON input"},
		{"sandbox missing", map[string]*fstest.MapFile{"claude/settings.json": file(`{}`)},
			"claude/settings.json: sandbox: missing"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fsys := repo()
			for name, f := range c.patch {
				if f == nil {
					delete(fsys, name)
					continue
				}
				fsys[name] = f
			}
			got := texts(Claude(fsys, []string{"never-merge", "agent-env"}))
			for _, line := range got {
				if strings.HasPrefix(line, c.want) {
					return
				}
			}
			t.Errorf("no problem %q in %q", c.want, got)
		})
	}
}

func TestClaudeAgentModelHaikuAndAbsent(t *testing.T) {
	for _, model := range []string{"model: haiku\n", ""} {
		fsys := repo()
		fsys["claude/agents/a.md"] = &fstest.MapFile{Data: []byte(strings.ReplaceAll(agent, "model: sonnet\n", model))}
		if got := Claude(fsys, []string{"never-merge", "agent-env"}); len(got) != 0 {
			t.Errorf("model %q: %v", model, texts(got))
		}
	}
}

func TestClaudeSkillModelIsNotChecked(t *testing.T) {
	fsys := repo()
	fsys["claude/skills/s/SKILL.md"] = &fstest.MapFile{Data: []byte(strings.Replace(skill, "---\n#", "model: opus\n---\n#", 1))}
	if got := Claude(fsys, []string{"never-merge", "agent-env"}); len(got) != 0 {
		t.Errorf("unexpected problems: %v", texts(got))
	}
}

func TestClaudeReportsEachUnknownHookOnce(t *testing.T) {
	fsys := repo()
	fsys["claude/settings.json"] = &fstest.MapFile{Data: []byte(`{` + sandbox + `,"hooks":{"A":[{"hooks":[{"command":"~/.local/bin/harness hook zz"},{"command":"~/.local/bin/harness hook aa x"}]}],"B":[{"hooks":[{"command":"~/.local/bin/harness hook zz"}]}],"SessionStart":[{"hooks":[{"type":"command","command":"~/.local/bin/harness hook agent-env"}]}]}}`)}
	got := texts(Claude(fsys, []string{"agent-env"}))
	want := []string{"claude/settings.json: unknown hook: aa", "claude/settings.json: unknown hook: zz"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestDotfilesEntryForms(t *testing.T) {
	full := "[dotfiles.\"~/.claude/skills/s\"]\nsource = \"../claude/skills/s\"\nmode = \"symlink\"\n[dotfiles.\"~/.claude/agents\"]\nsource = \"../claude/agents\"\n"
	fsys := repo()
	fsys["conf.d/harness.toml"] = &fstest.MapFile{Data: []byte(full)}
	if got := Claude(fsys, []string{"never-merge", "agent-env"}); len(got) != 0 {
		t.Errorf("unexpected problems: %v", texts(got))
	}
}

func TestClaudeReportsNothingWhenTheTreeIsBare(t *testing.T) {
	fsys := fstest.MapFS{"conf.d/harness.toml": {Data: []byte("[dotfiles]\n")}}
	if got := Claude(fsys, []string{"agent-env"}); len(got) != 0 {
		t.Errorf("unexpected problems: %v", texts(got))
	}
}

func TestClaudeConfigTomlIsOptional(t *testing.T) {
	fsys := repo()
	delete(fsys, "config.toml")
	if got := Claude(fsys, []string{"never-merge", "agent-env"}); len(got) != 0 {
		t.Errorf("unexpected problems: %v", texts(got))
	}
}

func TestDotfilesProblemsAreSortedHarnessFirst(t *testing.T) {
	fsys := repo()
	fsys["conf.d/harness.toml"] = &fstest.MapFile{Data: []byte(harnessConf + `"~/b" = { source = "../zz" }` + "\n" + `"~/c" = { source = "../aa" }` + "\n")}
	fsys["config.toml"] = &fstest.MapFile{Data: []byte(`[dotfiles]` + "\n" + `"~/d" = { source = "mm" }` + "\n")}
	got := strings.Join(texts(Claude(fsys, []string{"never-merge", "agent-env"})), "|")
	want := "conf.d/harness.toml: [dotfiles] source does not exist: ../aa|conf.d/harness.toml: [dotfiles] source does not exist: ../zz|config.toml: [dotfiles] source does not exist: mm"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
