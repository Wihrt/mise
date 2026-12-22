package lint

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/Wihrt/mise/harness/internal/domain"
)

const unsetLine = "unset $(git rev-parse --local-env-vars)"

var (
	linkPattern = regexp.MustCompile(`\[[^\]]*\]\(([^)\s]+)\)`)
	hookPattern = regexp.MustCompile(`^~/\.local/bin/harness hook (\S+)`)
)

// Claude checks the harness of the repository: the skills and agents, the [dotfiles] that deploy
// them, the test tasks and the hook commands of settings.json. hooks lists the names `harness hook`
// knows.
func Claude(repo fs.FS, hooks []string) []domain.Problem {
	var out []domain.Problem
	out = append(out, dotfiles(repo)...)
	out = append(out, testTasks(repo)...)
	out = append(out, skills(repo)...)
	out = append(out, agents(repo)...)
	out = append(out, hookCommands(repo, hooks)...)
	out = append(out, sandboxProblems(repo)...)
	return out
}

// sandboxProblems checks the sandbox block of settings.json.
func sandboxProblems(repo fs.FS) []domain.Problem {
	data, err := fs.ReadFile(repo, "claude/settings.json")
	if err != nil {
		return nil
	}
	var out []domain.Problem
	for _, text := range domain.SandboxProblems(data) {
		out = append(out, domain.Problem{File: "claude/settings.json", Text: text})
	}
	return out
}

const (
	harnessFile = "conf.d/harness.toml"
	configFile  = "config.toml"
)

// dotfileSources reads the [dotfiles] of a mise config file: the entries by target. ok is false
// when the file does not exist and optional is set; a problem is returned for any other failure.
func dotfileSources(repo fs.FS, file string, optional bool) (entries map[string]string, problems []domain.Problem) {
	data, err := fs.ReadFile(repo, file)
	if err != nil {
		if optional && errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, []domain.Problem{{File: file, Text: err.Error()}}
	}
	var config struct {
		Dotfiles map[string]struct{ Source string }
	}
	if err := toml.Unmarshal(data, &config); err != nil {
		return nil, []domain.Problem{{File: file, Text: err.Error()}}
	}
	entries = map[string]string{}
	for target, entry := range config.Dotfiles {
		entries[target] = entry.Source
	}
	return entries, nil
}

// dotfiles checks that every skill has its [dotfiles] entry in conf.d/harness.toml and that every
// source of it and of config.toml exists. A source is relative to the directory of its file.
func dotfiles(repo fs.FS) []domain.Problem {
	var out []domain.Problem
	harnessEntries, problems := dotfileSources(repo, harnessFile, false)
	out = append(out, problems...)
	configEntries, problems := dotfileSources(repo, configFile, true)
	if harnessEntries != nil {
		for _, skill := range subdirs(repo, "claude/skills") {
			if harnessEntries["~/.claude/skills/"+skill] != "../claude/skills/"+skill {
				out = append(out, domain.Problem{File: harnessFile, Text: "skill without a [dotfiles] entry: " + skill})
			}
		}
	}
	out = append(out, missingSources(repo, harnessFile, harnessEntries)...)
	out = append(out, problems...)
	out = append(out, missingSources(repo, configFile, configEntries)...)
	return out
}

// missingSources reports the sources of entries that do not exist, resolved from the directory of file.
func missingSources(repo fs.FS, file string, entries map[string]string) []domain.Problem {
	var sources []string
	for _, source := range entries {
		if source != "" {
			sources = append(sources, source)
		}
	}
	slices.Sort(sources)
	var out []domain.Problem
	for _, source := range sources {
		if _, err := fs.Stat(repo, path.Clean(path.Join(path.Dir(file), source))); err != nil {
			out = append(out, domain.Problem{File: file, Text: "[dotfiles] source does not exist: " + source})
		}
	}
	return out
}

// testTasks checks that every test and mutation task unsets the git environment.
func testTasks(repo fs.FS) []domain.Problem {
	var out []domain.Problem
	for _, dir := range []string{"mise-tasks/test", "mise-tasks/mutation"} {
		entries, _ := fs.ReadDir(repo, dir)
		for _, e := range entries {
			file := path.Join(dir, e.Name())
			data, _ := fs.ReadFile(repo, file)
			if !slices.Contains(strings.Split(string(data), "\n"), unsetLine) {
				out = append(out, domain.Problem{File: file, Text: "test task without the git env unset: " + file})
			}
		}
	}
	return out
}

// skills checks the SKILL.md of every skill.
func skills(repo fs.FS) []domain.Problem {
	var out []domain.Problem
	for _, skill := range subdirs(repo, "claude/skills") {
		file := "claude/skills/" + skill + "/SKILL.md"
		data, err := fs.ReadFile(repo, file)
		if err != nil {
			continue
		}
		out = append(out, document(repo, file, string(data), skill, "directory", false)...)
	}
	return out
}

// agents checks every agent file.
func agents(repo fs.FS) []domain.Problem {
	var out []domain.Problem
	entries, _ := fs.ReadDir(repo, "claude/agents")
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".md")
		if !ok {
			continue
		}
		file := "claude/agents/" + e.Name()
		data, _ := fs.ReadFile(repo, file)
		out = append(out, document(repo, file, string(data), name, "file", true)...)
	}
	return out
}

// document checks the frontmatter and the relative links of a skill or an agent; want is the name
// the frontmatter must carry and kind says where it comes from.
func document(repo fs.FS, file, content, want, kind string, agent bool) []domain.Problem {
	var out []domain.Problem
	problem := func(text string) { out = append(out, domain.Problem{File: file, Text: text}) }
	keys, ok := frontmatter(content)
	if !ok {
		problem("no frontmatter")
	} else {
		if keys["name"] != want {
			problem(fmt.Sprintf("name %q differs from %s %q", keys["name"], kind, want))
		}
		if keys["description"] == "" {
			problem("empty description")
		}
		if model, has := keys["model"]; agent && has && model != "sonnet" && model != "haiku" {
			problem(fmt.Sprintf("model %q is not sonnet or haiku", model))
		}
	}
	for _, m := range linkPattern.FindAllStringSubmatch(content, -1) {
		target := m[1]
		if strings.HasPrefix(target, "http") || strings.HasPrefix(target, "#") || strings.HasPrefix(target, "mailto:") {
			continue
		}
		target, _, _ = strings.Cut(target, "#")
		if _, err := fs.Stat(repo, path.Join(path.Dir(file), target)); err != nil {
			problem("broken link: " + m[1])
		}
	}
	return out
}

// hookCommands checks that every harness hook command of settings.json names a known hook.
func hookCommands(repo fs.FS, hooks []string) []domain.Problem {
	data, err := fs.ReadFile(repo, "claude/settings.json")
	if err != nil {
		return nil
	}
	var config struct {
		Hooks map[string][]struct {
			Hooks []struct{ Command string }
		}
	}
	if err := json.Unmarshal(data, &config); err != nil {
		return []domain.Problem{{File: "claude/settings.json", Text: err.Error()}}
	}
	unknown := map[string]bool{}
	for _, groups := range config.Hooks {
		for _, group := range groups {
			for _, h := range group.Hooks {
				if m := hookPattern.FindStringSubmatch(h.Command); m != nil && !slices.Contains(hooks, m[1]) {
					unknown[m[1]] = true
				}
			}
		}
	}
	var out []domain.Problem
	for _, name := range slices.Sorted(maps.Keys(unknown)) {
		out = append(out, domain.Problem{File: "claude/settings.json", Text: "unknown hook: " + name})
	}
	return out
}

// subdirs lists the directories of dir, none when it does not exist.
func subdirs(repo fs.FS, dir string) []string {
	entries, _ := fs.ReadDir(repo, dir)
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out
}
