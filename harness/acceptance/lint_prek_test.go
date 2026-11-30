package acceptance

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Slug lint-prek: PRK-001, PRK-002. Throwaway repositories are assembled from the files of
// claude/skills/repo-tooling/templates only; `mise run lint` is run in them.

// monoPrek is the prek pin of templates/mise.toml, which `lint` (prek run) needs.
func monoPrek(t *testing.T) string {
	t.Helper()
	m := regexp.MustCompile(`(?m)^prek = "[^"]+"`).FindString(monoTemplate(t, "mise.toml"))
	if m == "" {
		t.Fatal("mise.toml pins no prek")
	}
	return m + "\n"
}

// oneNewline ends a file assembled from template sections with exactly one newline, like a real file.
func oneNewline(s string) string { return strings.TrimRight(s, "\n") + "\n" }

func lintRun(t *testing.T, dir string) (int, string) {
	t.Helper()
	c, o, e := runBoth(t, dir, nil, "mise", "run", "lint")
	return c, o + e
}

func TestPRK001_LintValidatesRenovateConfigWithoutPinnedNode(t *testing.T) {
	tools := monoSection(t, "mise.toml", "[tools]")
	if regexp.MustCompile(`(?m)^node\s*=`).MatchString(tools) {
		t.Errorf("the [tools] of templates/mise.toml pins node:\n%s", tools)
	}

	r := newRepo(t)
	r.write("mise.toml", tools+"\n"+monoSection(t, "mise.toml", "[tasks.lint]")+"\n"+
		monoSection(t, "mise.toml", `[tasks."lint:secrets"]`)+"\n"+
		monoSection(t, "mise.toml", `[tasks."lint:typos"]`)+"\n"+
		monoSection(t, "mise.toml", `[tasks."lint:editorconfig"]`))
	r.write(".pre-commit-config.yaml", monoTemplate(t, "pre-commit-config.yaml"))
	r.write("renovate.json", monoTemplate(t, "renovate.json"))
	r.write(".editorconfig", monoTemplate(t, "editorconfig"))
	r.write("_typos.toml", monoTemplate(t, "_typos.toml"))
	r.sh("git", "add", "-A")
	r.sh("git", "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--no-verify", "-m", "base")

	if code, out := lintRun(t, r.dir); code != 0 {
		t.Fatalf("lint failed with the renovate.json of the template (exit %d):\n%s", code, out)
	}

	var cfg map[string]any
	if err := json.Unmarshal([]byte(monoTemplate(t, "renovate.json")), &cfg); err != nil {
		t.Fatal(err)
	}
	cfg["automerge"] = "yes" // a boolean option set to a string
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	r.write("renovate.json", string(b)+"\n")
	r.sh("git", "add", "-A")
	if code, out := lintRun(t, r.dir); code == 0 {
		t.Errorf("lint succeeded with an option of invalid type in renovate.json:\n%s", out)
	}
}

func TestPRK002_ServiceLintRunsOnlyServiceHooks(t *testing.T) {
	root := regexp.MustCompile(`(?m)^(\s*config_roots\s*=\s*)\[[^\]]*\]`).
		ReplaceAllString(monoTemplate(t, "monorepo.toml"), `${1}["services/a"]`)

	r := newRepo(t)
	r.write("mise.toml", root)
	r.write("services/a/mise.toml", oneNewline(monoSection(t, "mise.toml", "[tools]")+"\n"+
		monoSection(t, "mise.toml", "[tasks.lint]")+"\n"+monoSection(t, "mise.toml", `[tasks."lint:typos"]`)))
	r.write("services/a/.pre-commit-config.yaml", monoTemplate(t, "pre-commit-config.service.yaml"))
	r.write("services/a/notes.txt", "hello\n")
	r.sh("git", "add", "-A")
	r.sh("git", "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--no-verify", "-m", "base")

	svc := filepath.Join(r.dir, "services", "a")
	code, out := lintRun(t, svc)
	if code != 0 {
		t.Fatalf("lint failed on a clean service (exit %d):\n%s", code, out)
	}
	if !strings.Contains(strings.ToLower(out), "passed") {
		t.Errorf("lint ran no hook of the service:\n%s", out)
	}
	if strings.Contains(strings.ToLower(out), "renovate-config-validator") {
		t.Errorf("hook renovate-config-validator ran in the service:\n%s", out)
	}

	r.write("services/a/notes.txt", "hello \n")
	r.sh("git", "add", "-A")
	if code, out := lintRun(t, svc); code == 0 {
		t.Errorf("lint succeeded with trailing whitespace in a service file:\n%s", out)
	}
}
