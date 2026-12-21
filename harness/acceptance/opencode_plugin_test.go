package acceptance

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// repoRoot is the root of this repository: the parent of the Go module.
func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if exists(filepath.Join(dir, "go.mod")) {
			return filepath.Dir(dir)
		}
		if parent := filepath.Dir(dir); parent != dir {
			dir = parent
			continue
		}
		t.Fatal("go.mod not found above the working directory")
	}
}

// runOpenCode runs OpenCode headless on project, with the repository's plugin, against a fake provider that
// replays script. pathDirs is the PATH of the run. It returns the provider once OpenCode has exited.
func runOpenCode(t *testing.T, project string, pathDirs []string, script []step, auto bool) *fakeProvider {
	t.Helper()
	opencode, err := exec.LookPath("opencode")
	if err != nil {
		t.Fatalf("opencode not found on PATH: %v", err)
	}
	plugin := filepath.Join(repoRoot(t), "opencode", "plugins", "harness.ts")
	src, err := os.ReadFile(plugin) //nolint:gosec // G304: path built from the repository root
	if err != nil {
		t.Fatalf("the plugin is missing: %v", err)
	}
	write(t, filepath.Join(project, ".opencode", "plugins", "harness.ts"), string(src))

	prov := startFakeProvider(t, script)
	cfg, err := json.Marshal(map[string]any{
		"$schema": "https://opencode.ai/config.json", "autoupdate": false, "share": "disabled",
		"provider": map[string]any{"fake": map[string]any{
			"npm": "@ai-sdk/openai-compatible", "name": "Fake",
			"options": map[string]any{"baseURL": prov.URL, "apiKey": "fake"},
			"models":  map[string]any{"m": map[string]any{"name": "m", "tool_call": true, "limit": map[string]int{"context": 100000, "output": 4000}}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(project, "opencode.json"), string(cfg))

	state := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	args := []string{"run", "--standalone"}
	if auto {
		args = append(args, "--auto")
	}
	args = append(args, "-m", "fake/m", "do it")
	cmd := exec.CommandContext(ctx, opencode, args...) //nolint:gosec // G204: the tests choose the command
	cmd.Dir = project
	cmd.Env = []string{
		"HOME=" + state,
		"PATH=" + strings.Join(pathDirs, string(os.PathListSeparator)),
		"XDG_CONFIG_HOME=" + filepath.Join(state, "config"),
		"XDG_DATA_HOME=" + filepath.Join(state, "data"),
		"XDG_STATE_HOME=" + filepath.Join(state, "state"),
		"XDG_CACHE_HOME=" + filepath.Join(state, "cache"),
		"NO_PROXY=127.0.0.1,localhost", "no_proxy=127.0.0.1,localhost",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com",
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("opencode run: %v\n%s", err, out)
	}
	return prov
}

// harnessDir is a folder holding the harness under test, named `harness`.
func harnessDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Symlink(harness, filepath.Join(dir, "harness")); err != nil {
		t.Fatal(err)
	}
	return dir
}

// [OCB-009]
func TestOCB009_ARefusedCommandIsNotRunAndTheModelGetsTheReason(t *testing.T) {
	_, worktree := worktreeRepo(t)
	headBefore := strings.TrimSpace(runGit(t, worktree, "rev-parse", "HEAD"))
	opencode, err := exec.LookPath("opencode")
	if err != nil {
		t.Fatalf("opencode not found on PATH: %v", err)
	}
	path := []string{harnessDir(t), filepath.Dir(opencode), "/usr/bin", "/bin"}

	prov := runOpenCode(t, worktree, path, []step{
		{shell: "git commit --allow-empty --no-verify -m refused"},
		{shell: "touch legit-marker"},
		{text: "done"},
	}, true)

	if got := strings.TrimSpace(runGit(t, worktree, "rev-parse", "HEAD")); got != headBefore {
		t.Errorf("the refused commit ran: HEAD %s, was %s", got, headBefore)
	}
	reqs := prov.Requests()
	var results [][]string
	for _, r := range reqs {
		results = append(results, toolResults(r))
	}
	if len(results) < 3 || len(results[1]) == 0 || !strings.Contains(strings.Join(results[1], "\n"), "Bypassing git hooks is refused") {
		t.Errorf("the request after the refused call does not carry the guard's reason; tool results per request: %q", results)
	}
	if !exists(filepath.Join(worktree, "legit-marker")) {
		t.Errorf("the legitimate command left no effect: legit-marker is missing")
	}
}

// [OCB-010]
func TestOCB010_WithoutAHarnessAnswerTheToolCallIsRefused(t *testing.T) {
	opencode, err := exec.LookPath("opencode")
	if err != nil {
		t.Fatalf("opencode not found on PATH: %v", err)
	}
	base := []string{filepath.Dir(opencode), "/usr/bin", "/bin"}
	for _, d := range base {
		if exists(filepath.Join(d, "harness")) {
			t.Fatalf("setup: harness is resolvable in %s", d)
		}
	}
	cases := []struct{ name, fake string }{
		{name: "harness not found"},
		{name: "harness exits in error", fake: "#!/bin/sh\nexit 3\n"},
		{name: "harness prints no decision", fake: "#!/bin/sh\necho 'not json'\n"},
		{name: "harness prints an unknown decision", fake: "#!/bin/sh\necho '{\"decision\":\"maybe\"}'\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, worktree := worktreeRepo(t)
			path := base
			if c.fake != "" {
				dir := t.TempDir()
				write(t, filepath.Join(dir, "harness"), c.fake)
				if err := os.Chmod(filepath.Join(dir, "harness"), 0o755); err != nil { //nolint:gosec // G302: a test executable
					t.Fatal(err)
				}
				path = append([]string{dir}, base...)
			}

			prov := runOpenCode(t, worktree, path, []step{{shell: "touch marker"}, {text: "done"}}, true)

			if exists(filepath.Join(worktree, "marker")) {
				t.Errorf("the command ran: marker exists")
			}
			var refused bool
			var seen []string
			for _, r := range prov.Requests() {
				for _, res := range toolResults(r) {
					seen = append(seen, res)
					var parsed struct {
						Error any `json:"error"`
					}
					if json.Unmarshal([]byte(res), &parsed) == nil && parsed.Error != nil {
						refused = true
					}
				}
			}
			if !refused {
				t.Errorf("no tool result carries a refusal; tool results: %q", seen)
			}
		})
	}
}

// runGit runs git in dir and returns its output.
func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	code, out := run(t, dir, nil, "git", args...)
	if code != 0 {
		t.Fatalf("git %v: exit %d\n%s", args, code, out)
	}
	return out
}
