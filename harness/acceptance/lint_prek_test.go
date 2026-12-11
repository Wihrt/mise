package acceptance

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// Slug lint-prek: PRK-001, PRK-002. Throwaway repositories are assembled from the template tree of
// claude/skills/repo-tooling/templates only (fromTemplates); `mise run lint` is run in them.

func lintRun(t *testing.T, dir string) (int, string) {
	t.Helper()
	c, o, e := runBoth(t, dir, nil, "mise", "run", "lint")
	return c, o + e
}

// [PRK-001]
func TestPRK001_LintValidatesRenovateConfigWithoutPinnedNode(t *testing.T) {
	r := newRepo(t)
	fromTemplates(t, r.dir)
	var cfg struct {
		Tools map[string]any `toml:"tools"`
	}
	if err := toml.Unmarshal([]byte(read(t, filepath.Join(r.dir, "mise.toml"))), &cfg); err != nil {
		t.Fatal(err)
	}
	if _, ok := cfg.Tools["node"]; ok {
		t.Errorf("the template pins node: %v", cfg.Tools)
	}
	r.write(".pre-commit-config.yaml", monoTemplate(t, "pre-commit-config.yaml"))
	r.write("renovate.json", monoTemplate(t, "renovate.json"))
	r.write(".editorconfig", monoTemplate(t, "editorconfig"))
	r.write("_typos.toml", monoTemplate(t, "_typos.toml"))
	r.sh("git", "add", "-A")
	r.sh("git", "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--no-verify", "-m", "base")

	if code, out := lintRun(t, r.dir); code != 0 {
		t.Fatalf("lint failed with the renovate.json of the template (exit %d):\n%s", code, out)
	}

	var renovate map[string]any
	if err := json.Unmarshal([]byte(monoTemplate(t, "renovate.json")), &renovate); err != nil {
		t.Fatal(err)
	}
	renovate["automerge"] = "yes" // a boolean option set to a string
	b, err := json.MarshalIndent(renovate, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	r.write("renovate.json", string(b)+"\n")
	r.sh("git", "add", "-A")
	if code, out := lintRun(t, r.dir); code == 0 {
		t.Errorf("lint succeeded with an option of invalid type in renovate.json:\n%s", out)
	}
}

// [PRK-002]
func TestPRK002_ServiceLintRunsOnlyServiceHooks(t *testing.T) {
	root := regexp.MustCompile(`(?m)^(\s*config_roots\s*=\s*)\[[^\]]*\]`).
		ReplaceAllString(monoTemplate(t, "monorepo.toml"), `${1}["services/a"]`)

	r := newRepo(t)
	r.write("mise.toml", root)
	fromTemplates(t, filepath.Join(r.dir, "services", "a"))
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
