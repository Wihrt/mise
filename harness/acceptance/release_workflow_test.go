package acceptance

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

type wfStep struct {
	If   string `yaml:"if"`
	Run  string `yaml:"run"`
	Uses string `yaml:"uses"`
}

type wfJob struct {
	If    string   `yaml:"if"`
	Steps []wfStep `yaml:"steps"`
}

type wfFile struct {
	On          map[string]any    `yaml:"on"`
	Permissions map[string]string `yaml:"permissions"`
	Concurrency any               `yaml:"concurrency"`
	Jobs        map[string]wfJob  `yaml:"jobs"`
}

func TestREL003_ReleaseWorkflowIsWired(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), ".github", "workflows", "release.yml"))
	if err != nil {
		t.Fatalf("workflow file: %v", err)
	}
	var wf wfFile
	if err := yaml.Unmarshal(raw, &wf); err != nil {
		t.Fatal(err)
	}

	// Trigger: push on main limited to harness/**.
	push, ok := wf.On["push"].(map[string]any)
	if !ok {
		t.Fatalf("on.push missing: %v", wf.On)
	}
	if !anyContains(push["branches"], "main") {
		t.Errorf("push.branches should contain main: %v", push["branches"])
	}
	if !anyContains(push["paths"], "harness/**") {
		t.Errorf("push.paths should contain harness/**: %v", push["paths"])
	}

	if wf.Permissions["contents"] != "write" {
		t.Errorf("permissions.contents = %q, want write", wf.Permissions["contents"])
	}
	if wf.Concurrency == nil {
		t.Error("concurrency group missing")
	}

	var releaseJob string
	var bump, build, release *wfStep
	for name, job := range wf.Jobs {
		for i := range job.Steps {
			s := &job.Steps[i]
			switch {
			case strings.Contains(s.Run, "cog bump --auto --dry-run"):
				bump = s
			case strings.Contains(s.Run, "mise run build:release"):
				build = s
			case strings.Contains(s.Run, "gh release create"):
				release = s
				releaseJob = name
			}
			for _, banned := range []string{"git push", "git tag", "git commit"} {
				if strings.Contains(s.Run, banned) {
					t.Errorf("job %s runs %q", name, banned)
				}
			}
		}
	}
	if bump == nil {
		t.Error("no step runs `cog bump --auto --dry-run`")
	}
	if build == nil {
		t.Error("no step runs `mise run build:release`")
	} else if !strings.Contains(build.If, "version") {
		t.Errorf("build step if %q does not reference the version output", build.If)
	}
	if release == nil {
		t.Fatal("no step runs `gh release create`")
	}
	if !strings.Contains(release.Run, "dist/*") || !strings.Contains(release.Run, "--target") {
		t.Errorf("gh release create should use dist/* and --target: %q", release.Run)
	}
	if !strings.Contains(release.If, "version") {
		t.Errorf("release step if %q does not reference the version output", release.If)
	}

	// Another job checks the published version through mise.
	verified := false
	for name, job := range wf.Jobs {
		if name == releaseJob {
			continue
		}
		for _, s := range job.Steps {
			if strings.Contains(s.Run, "mise exec github:Wihrt/mise@") && strings.Contains(s.Run, "harness version") {
				verified = true
			}
		}
	}
	if !verified {
		t.Error("no job other than the release job runs `mise exec github:Wihrt/mise@… harness version`")
	}
}

func anyContains(v any, want string) bool {
	l, ok := v.([]any)
	if !ok {
		return false
	}
	return slices.ContainsFunc(l, func(e any) bool { s, _ := e.(string); return s == want })
}
