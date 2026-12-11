package acceptance

import (
	"strings"
	"testing"
)

// [HFP-003]
func TestHFP003_UntrackedFilesOfTheWorktreeDoNotBlockACommit(t *testing.T) {
	dir := tooledRepo(t, "go")
	write(t, dir+"/mise-tasks/test/api", fileTask("API tests", ""))

	wantDecision(t, dir, `git commit -m "test(x): acceptance"`, "allow")
}

// [HFP-004]
func TestHFP004_AnUntooledIndexIsStillRefused(t *testing.T) {
	dir := tooledRepo(t, "go")
	edit(t, dir, "mise.toml", "[tasks.test]", "[tasks.api]\ndescription = \"API tests\"\nrun = \"true\"\n\n[tasks.test]")
	regenDocs(t, dir)
	run1(t, dir, "git", "add", "mise.toml", "MISE.md")

	out := wantDecision(t, dir, `git commit -m "feat(x): y"`, "deny")
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "MISSING") && strings.Contains(l, "api") && strings.Contains(l, "mise-tasks") {
			goto cited
		}
	}
	t.Errorf("the refusal does not cite the MISSING line of the api task:\n%s", out)
cited:
	with(t, out, "harness local tooling --repo "+dir)
}
