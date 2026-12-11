package acceptance

import "testing"

// Slug mutation-helm: MUT-004. A throwaway repository holding the chart charts/demo is assembled from the template
// tree of claude/skills/repo-tooling/templates (parts mutation and helm), where `mise run mutation:helm:demo` is run
// against CHECK_BASE.

const (
	helmChart   = "apiVersion: v2\nname: demo\nversion: 0.1.0\n"
	helmValues  = "{}\n"
	helmCMBase  = "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: demo\ndata:\n  greeting: hello\n"
	helmCMPort  = helmCMBase + "  port: \"8080\"\n"
	helmExtra   = "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: extra\ndata:\n  other: value\n"
	helmSuiteHd = "suite: cm\ntemplates:\n  - templates/cm.yaml\ntests:\n  - it: renders the config map\n    asserts:\n      - equal:\n          path: data.greeting\n          value: hello\n"
	helmSuitePt = "      - equal:\n          path: data.port\n          value: \"8080\"\n"
	helmSuiteMd = "      - equal:\n          path: apiVersion\n          value: v1\n      - equal:\n          path: kind\n          value: ConfigMap\n      - equal:\n          path: metadata.name\n          value: demo\n"
	helmIgnore  = ".tdd\n"
)

// helmMise makes dir a repository of the template tree: the common mutation part and the Helm part, with
// `<chart>` replaced by demo and `<chart-dir>` by charts/demo.
func helmMise(t *testing.T, dir string) {
	t.Helper()
	fromTemplates(t, dir, "mutation", "helm")
	fillPlaceholders(t, dir, "<chart-dir>", "charts/demo")
	fillPlaceholders(t, dir, "<chart>", "demo")
}

// mutationHelm builds a repository whose first commit (CHECK_BASE) holds the chart, applies change
// in a second commit, runs `mise run mutation:helm:demo` and returns its exit code and output.
func mutationHelm(t *testing.T, change files) (int, string) {
	t.Helper()
	r := newRepo(t)
	helmMise(t, r.dir)
	r.write("charts/demo/Chart.yaml", helmChart)
	r.write("charts/demo/values.yaml", helmValues)
	r.write("charts/demo/templates/cm.yaml", helmCMBase)
	r.write("charts/demo/tests/cm_test.yaml", helmSuiteHd)
	r.write(".gitignore", helmIgnore)
	r.sh("git", "add", "-A")
	r.sh("git", "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "base")
	base := r.sh("git", "rev-parse", "HEAD")
	for name, content := range change {
		r.write(name, content)
	}
	r.sh("git", "add", "-A")
	r.sh("git", "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "change")
	return run(t, r.dir, []string{"CHECK_BASE=" + base}, "mise", "run", "mutation:helm:demo")
}

// [MUT-004]
func TestMUT004_UncheckedFieldFails(t *testing.T) {
	code, out := mutationHelm(t, files{"charts/demo/templates/cm.yaml": helmCMPort})
	if code == 0 {
		t.Errorf("mutation:helm:demo succeeded although no assertion covers the changed field:\n%s", out)
	}
}

// [MUT-004]
func TestMUT004_UnrenderedTemplateFails(t *testing.T) {
	code, out := mutationHelm(t, files{"charts/demo/templates/extra.yaml": helmExtra})
	if code == 0 {
		t.Errorf("mutation:helm:demo succeeded although no suite renders the changed template:\n%s", out)
	}
}

// [MUT-004]
// helm-mutation-test mutates the whole touched template, so the success suite checks every field of it.
func TestMUT004_CheckedFieldSucceeds(t *testing.T) {
	code, out := mutationHelm(t, files{
		"charts/demo/templates/cm.yaml":  helmCMPort,
		"charts/demo/tests/cm_test.yaml": helmSuiteHd + helmSuiteMd + helmSuitePt,
	})
	if code != 0 {
		t.Errorf("mutation:helm:demo failed although the suite checks every field of the changed template (exit %d):\n%s", code, out)
	}
}

// [MUT-004]
func TestMUT004_NoChartChangeSucceeds(t *testing.T) {
	code, out := mutationHelm(t, files{"README.md": "hello\n"})
	if code != 0 {
		t.Errorf("mutation:helm:demo failed although no chart file changed (exit %d):\n%s", code, out)
	}
}
