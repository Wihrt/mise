package acceptance

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// These tests run the real graph of .archon/workflows/factory.yaml with the pinned archon, on a trial repository: the
// real `archon:*` and `factory:*` tasks, the real qg, agents served by a fake Claude Code (testdata/fake-claude/claude)
// and a fake forge. Only what judges the trial's content is controlled: the tasks `setup` and `check`, and
// `qg local tooling`, `qg criteria` and `qg diagram`.

// arnOpts shapes the fake agents of one test.
type arnOpts struct {
	slugs      string // the tasks the plan lists, separated by blanks (default: "un")
	planOmits  bool   // the first plan omits criterion TRY-002, the next one names it
	wrong      int    // wrong deliveries before the right one; -1: never a right one
	silent     int    // passes where the implementer commits nothing
	taskKO     int    // refusals of the task review before it approves; -1: always refuses
	reviewEdit bool   // the task review modifies a tracked file
	publishKO  bool   // the remote refuses the branches
}

type arnTrial struct {
	t           *testing.T
	dir, count  string // count: folder outside the clone where the fake agents write what they did and read
	remote, log string
	env         []string
	bin         string
}

const arnAgents = `set -eu
say() { echo "$*" >> @C@/events; }
again() { grep -c "^$1\$" @C@/events || true; }
note() { mise run factory:feedback 2>/dev/null > "@C@/note-$1-$2"; cp "$(git rev-parse --git-path archon-gate)" "@C@/gate-$1-$2" 2>/dev/null || true; }
commit() { git add -A; git -c user.name=fake -c user.email=fake@example.com -c commit.gpgsign=false commit -qm "$1"; }
slug=$(cat "$(git rev-parse --git-path factory-current)" 2>/dev/null || true)
`

// arnScripts returns the fake agents, by command file.
func arnScripts() map[string]string {
	return map[string]string{
		"factory-plan": `say plan; n=$(again plan); note plan "$n"; pwd > @C@/worktree
ids="TRY-001 TRY-002"; if [ @OMITS@ = true ] && [ "$n" = 1 ]; then ids=TRY-001; fi
mkdir -p docs/superpowers/plans
{ echo "# Plan $n"; for s in @SLUGS@; do printf '\n### Task 1: titre\n\n**Slug** @Q@%s@Q@, critères %s.\n' "$s" "$ids"; done; } > docs/superpowers/plans/plan.md
commit "docs(plan): plan"
`,
		"factory-acceptation": `say "acceptance $slug"; n=$(again "acceptance $slug"); note acceptance "$n"
echo "$n" > "acc-$slug.txt"; commit "test($slug): acceptance"
`,
		"factory-implementation": `say "implement $slug"; n=$(again "implement $slug"); note implement "$n"
if [ "$n" -le @SILENT@ ]; then echo "BLOCKED: le critère se contredit"; exit 0; fi
if [ @WRONG@ -lt 0 ] || [ "$n" -le @WRONG@ ]; then echo "faux $n" > code.txt; else echo "juste $slug $n" > code.txt; fi
commit "feat($slug): livraison $n"
`,
		"factory-revue-tache": `say review; n=$(again review)
if [ @EDIT@ = true ]; then echo modifie >> code.txt; fi
if [ @KO@ -lt 0 ] || [ "$n" -le @KO@ ]; then echo "ecart: il manque un test"; echo "REVUE KO"; else echo "REVUE OK"; fi
`,
		"factory-revue": "say final_review; echo 'REVUE OK'\n",
	}
}

// arnHome is an Archon home with the Claude provider, installed once for all the tests.
var arnHome = sync.OnceValues(func() (string, error) {
	home := filepath.Join(binDir, "archon-home")
	bin, err := arnBin()
	if err != nil {
		return home, err
	}
	// The second command creates the database, which the parallel tests would otherwise create at the same time.
	for _, args := range [][]string{{"provider", "add", "claude"}, {"project", "list"}} {
		cmd := exec.Command(bin, args...) //nolint:gosec,noctx // G204: the pinned archon
		cmd.Env = append(os.Environ(), "ARCHON_HOME="+home, "ARCHON_TELEMETRY_DISABLED=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			return home, fmt.Errorf("archon %v: %w\n%s", args, err, out)
		}
	}
	return home, nil
})

// arnBin is the archon under test: $ARCHON, else the one mise pins.
func arnBin() (string, error) {
	if bin := os.Getenv("ARCHON"); bin != "" {
		return bin, nil
	}
	out, err := exec.Command("mise", "which", "archon").Output() //nolint:noctx // a short lookup
	return strings.TrimSpace(string(out)), err
}

func arnTrialRepo(t *testing.T, o arnOpts) *arnTrial {
	t.Helper()
	home, err := arnHome()
	if err != nil {
		t.Fatalf("archon home: %v", err)
	}
	bin, err := arnBin()
	if err != nil {
		t.Fatalf("archon: %v", err)
	}
	if o.slugs == "" {
		o.slugs = "un"
	}
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// Not newRepo, which sets the environment of the process: these tests run in parallel.
	// Archon names a local project after its folder.
	dir, err := os.MkdirTemp(parent, "essai-")
	if err != nil {
		t.Fatal(err)
	}
	r := &repo{t: t, dir: dir}
	r.sh("git", "init", "-q", "-b", "main")
	f := &arnTrial{t: t, dir: dir, count: t.TempDir(), bin: bin}
	root := fabroRoot(t)
	for _, rel := range []string{".archon", "mise-tasks/archon", "mise-tasks/factory"} {
		fabroCopy(t, root, dir, rel)
	}
	values := strings.NewReplacer("@C@", f.count, "@QG@", qg, "@Q@", "`", "@SLUGS@", o.slugs, "@OMITS@", strconv.FormatBool(o.planOmits),
		"@WRONG@", strconv.Itoa(o.wrong), "@SILENT@", strconv.Itoa(o.silent), "@KO@", strconv.Itoa(o.taskKO), "@EDIT@", strconv.FormatBool(o.reviewEdit))
	for name, s := range arnScripts() {
		write(t, filepath.Join(dir, "fake", name+".sh"), values.Replace(arnAgents+s))
	}
	script := func(rel, body string) {
		write(t, filepath.Join(dir, rel), "#!/usr/bin/env bash\nset -euo pipefail\n"+values.Replace(body))
	}
	script("fake/qg", `case "$1" in
	local | diagram) exit 0 ;;
	criteria) for id in TRY-001 TRY-002; do grep -rq "$id" docs/superpowers/plans || { echo "NOT PLANNED $id"; exit 1; }; done ;;
	*) exec @QG@ "$@" ;;
esac
`)
	script("mise-tasks/setup", "mkdir -p .tdd\ncp fake/qg .tdd/qg\nchmod +x .tdd/qg\n")
	script("mise-tasks/check", "echo check >> @C@/events\ngrep -q '^juste' code.txt || { echo \"CODE FAUX $(cat code.txt)\"; exit 1; }\n")
	write(t, filepath.Join(dir, ".gitignore"), ".tdd/\n")
	write(t, filepath.Join(dir, "mise.toml"), "[settings]\noffline = true\n")
	f.remote = fsRemote(t, r, "https://github.com/essai/depot.git")
	forge, log := fsForgeBin(t)
	f.log = log
	r.commit(files{"docs/superpowers/specs/2026-12-22-essai-design.md": "Critères : TRY-001, TRY-002\n"}, "docs(spec): essai")
	r.sh("git", "push", "-q", "-u", "origin", "main")
	if o.publishKO {
		hook := filepath.Join(f.remote, "hooks", "pre-receive")
		write(t, hook, "#!/bin/sh\nexit 1\n")
		if err := os.Chmod(hook, 0o700); err != nil { //nolint:gosec // G302: a hook of the test
			t.Fatal(err)
		}
	}
	claude, err := filepath.Abs(filepath.Join("testdata", "fake-claude", "claude"))
	if err != nil {
		t.Fatal(err)
	}
	f.env = []string{
		"ARCHON_HOME=" + home, "ARCHON_TELEMETRY_DISABLED=1", "ARCHON_USER_ID=essai", "CLAUDE_BIN_PATH=" + claude, "ANTHROPIC_API_KEY=factice",
		"MISE_TRUSTED_CONFIG_PATHS=" + parent, "MISE_YES=1", "CHECK_REPORT_DIR=", "CHECK_JUNIT=", "CHECK_QG=",
		"PATH=" + forge + ":" + os.Getenv("PATH"),
	}
	return f
}

// archon runs a command of the pinned archon from the trial repository.
func (f *arnTrial) archon(args ...string) string {
	f.t.Helper()
	code, out, errOut := runBoth(f.t, f.dir, f.env, f.bin, args...)
	if code != 0 {
		f.t.Fatalf("archon %v: exit %d\n%s%s", args, code, out, errOut)
	}
	return out
}

func arnJSON(t *testing.T, out string, v any) {
	t.Helper()
	if err := json.Unmarshal([]byte(out), v); err != nil {
		t.Fatalf("%v in:\n%s", err, out)
	}
}

// run starts the workflow, answers its questions in order ("approve", "reject: text", "acceptance: text"…) and returns
// the status of the run when it ends, or "paused" at the first question left without an answer, whose text is asked.
func (f *arnTrial) run(answers ...string) (status, asked string) {
	f.t.Helper()
	var added struct{ Project struct{ ID string } }
	arnJSON(f.t, f.archon("project", "add", "--path", f.dir), &added)
	started := f.archon("workflow", "run", "--workflow", "factory", "--project", added.Project.ID,
		"--input", "spec=docs/superpowers/specs/2026-12-22-essai-design.md", "--message", "essai")
	id := arnRunID.FindString(started)
	if id == "" {
		f.t.Fatalf("no run id in:\n%s", started)
	}
	logs := ""
	defer func() {
		f.t.Cleanup(func() {
			if f.t.Failed() {
				f.t.Logf("events:\n%s\n%s", strings.Join(f.events(), "\n"), logs)
			}
		})
	}()
	answered := ""
	for deadline := time.Now().Add(90 * time.Second); time.Now().Before(deadline); time.Sleep(300 * time.Millisecond) {
		var run struct{ Status string }
		arnJSON(f.t, f.archon("workflow", "get", id, "--json"), &run)
		if run.Status != "paused" {
			if slices.Contains([]string{"completed", "failed", "cancelled"}, run.Status) {
				logs = arnErrors(f.archon("workflow", "logs", id))
				if len(answers) > 0 {
					f.t.Errorf("the run is %s with %d answers left: %v", run.Status, len(answers), answers)
				}
				return run.Status, ""
			}
			continue
		}
		var queue struct {
			Items []struct{ Kind, Ref, Message string }
		}
		arnJSON(f.t, f.archon("workflow", "attention", "--json"), &queue)
		for _, item := range queue.Items {
			if item.Kind != "ask" || item.Ref == answered || !strings.HasPrefix(item.Ref, id) {
				continue
			}
			if len(answers) == 0 {
				return "paused", item.Message
			}
			choice, text, _ := strings.Cut(answers[0], ": ")
			answers, answered = answers[1:], item.Ref
			args := []string{"workflow", "answer", "--ref", item.Ref, "--choose", choice}
			if text != "" {
				args = append(args, "--text", text)
			}
			f.archon(args...)
			f.archon("workflow", "resume", "--run", id)
		}
	}
	f.t.Fatal("the run did not end within 90 s")
	return "", ""
}

// arnErrors keeps the lines of a run's log that say why it failed.
func arnErrors(logs string) string {
	return strings.Join(slices.DeleteFunc(lines(logs), func(l string) bool { return !strings.Contains(l, `"error":"`) }), "\n")
}

var arnRunID = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)

func (f *arnTrial) events() []string {
	p := filepath.Join(f.count, "events")
	if !exists(p) {
		return nil
	}
	return lines(read(f.t, p))
}

// note is what an agent's pass read before working: "note" is the instruction, "gate" the last failed output.
func (f *arnTrial) note(kind, role string, pass int) string {
	f.t.Helper()
	return read(f.t, filepath.Join(f.count, kind+"-"+role+"-"+strconv.Itoa(pass)))
}

// published returns the branches the run pushed, sorted.
func (f *arnTrial) published() []string {
	f.t.Helper()
	_, out := run(f.t, f.remote, nil, "git", "branch", "--list", "--format=%(refname:short)", "factory/*")
	return lines(strings.TrimSpace(out))
}

func (f *arnTrial) nothingPublished() {
	f.t.Helper()
	if got := f.published(); len(got) != 0 || exists(f.log) {
		f.t.Errorf("published %v, want nothing", got)
	}
}

func arnWant(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: got %q, want %q", what, got, want)
	}
}

// [ARN-006] every task, tests first, becomes a merge request on the one below.
func TestARN006_ThePlanBecomesAStack(t *testing.T) {
	t.Parallel()
	f := arnTrialRepo(t, arnOpts{slugs: "un deux"})
	status, _ := f.run("approve", "approve")
	arnWant(t, "status", status, "completed")
	arnWant(t, "events", f.events(), []string{
		"plan", "acceptance un", "implement un", "check", "review", "acceptance deux", "implement deux", "check", "review", "final_review",
	})
	arnWant(t, "merge requests", read(t, f.log),
		"factory/essai-un\tmain\tfeat(un): livraison 1\nfactory/essai-deux\tfactory/essai-un\tfeat(deux): livraison 1\n")
	for branch, want := range map[string]string{
		"main..factory/essai-un":               "docs(plan): plan\ntest(un): acceptance\nfeat(un): livraison 1\n",
		"factory/essai-un..factory/essai-deux": "test(deux): acceptance\nfeat(deux): livraison 1\n",
	} {
		_, got := run(t, f.remote, nil, "git", "log", "--reverse", "--format=%s", branch)
		arnWant(t, branch, got, want)
	}
}

// [ARN-007] a red check calls the implementer again, with the output of the check.
func TestARN007_RedCheckGoesBackToTheImplementer(t *testing.T) {
	t.Parallel()
	f := arnTrialRepo(t, arnOpts{wrong: 1})
	status, _ := f.run("approve", "approve")
	arnWant(t, "status", status, "completed")
	arnWant(t, "events", f.events(), []string{"plan", "acceptance un", "implement un", "check", "implement un", "check", "review", "final_review"})
	if got := f.note("gate", "implement", 2); !strings.Contains(got, "CODE FAUX faux 1") {
		t.Errorf("the second pass did not read the red check:\n%s", got)
	}
	arnWant(t, "branches", f.published(), []string{"factory/essai-un"})
}

// [ARN-008] a check that stays red goes to a human with its output; stopping there publishes nothing.
func TestARN008_CheckStaysRedAsksAndStoppingPublishesNothing(t *testing.T) {
	t.Parallel()
	f := arnTrialRepo(t, arnOpts{wrong: -1})
	status, _ := f.run("approve", "stop")
	arnWant(t, "status", status, "cancelled")
	arnWant(t, "checks", facCount(f.events(), "check"), 3)
	arnWant(t, "reviews", facCount(f.events(), "review"), 0)
	f.nothingPublished()
}

// [ARN-009] a plan that forgets a criterion goes back to its author, who reads which one; nothing starts unapproved.
//
// [ARN-015] the worktree the run waits in is one where the guard require-worktree accepts edits.
func TestARN009_ARN015_IncompletePlanIsSentBackAndWaitsWhereTheGuardAllowsEdits(t *testing.T) {
	t.Parallel()
	f := arnTrialRepo(t, arnOpts{planOmits: true})
	status, _ := f.run()
	arnWant(t, "status", status, "paused")
	arnWant(t, "events", f.events(), []string{"plan", "plan"})
	if got := f.note("gate", "plan", 2); !strings.Contains(got, "NOT PLANNED TRY-002") {
		t.Errorf("the second plan did not read the missing criterion:\n%s", got)
	}
	f.nothingPublished()

	worktree := strings.TrimSpace(read(t, filepath.Join(f.count, "worktree")))
	for path, want := range map[string]string{filepath.Join(worktree, "code.txt"): "allow", filepath.Join(f.dir, "code.txt"): "deny"} {
		input, err := json.Marshal(map[string]any{"tool_name": "Edit", "cwd": worktree, "tool_input": map[string]string{"file_path": path}})
		if err != nil {
			t.Fatal(err)
		}
		code, out, _ := hookRun(t, worktree, "require-worktree", string(input))
		if got := decision(code, out); got != want {
			t.Errorf("require-worktree on %s: %q, want %q\n%s", path, got, want, out)
		}
	}
}

// [ARN-010] a refused plan is written again with the human's text.
func TestARN010_RefusedPlanComesBackWithTheText(t *testing.T) {
	t.Parallel()
	f := arnTrialRepo(t, arnOpts{})
	status, _ := f.run("reject: l'ordre des tâches", "approve", "approve")
	arnWant(t, "status", status, "completed")
	arnWant(t, "plans", facCount(f.events(), "plan"), 2)
	arnWant(t, "instruction", strings.TrimSpace(f.note("note", "plan", 2)), "l'ordre des tâches")
}

// [ARN-011] an implementer that delivers nothing goes to a human at once, with its message; the answer reaches the agent.
func TestARN011_NothingDeliveredAsksAndTheTextReachesTheAgent(t *testing.T) {
	t.Parallel()
	f := arnTrialRepo(t, arnOpts{silent: 1})
	status, _ := f.run("approve", "acceptance: le critère vise \"x\" et $y", "approve")
	arnWant(t, "status", status, "completed")
	arnWant(t, "events", f.events(), []string{
		"plan", "acceptance un", "implement un", "acceptance un", "implement un", "check", "review", "final_review",
	})
	arnWant(t, "instruction", strings.TrimSpace(f.note("note", "acceptance", 2)), `le critère vise "x" et $y`)

	f = arnTrialRepo(t, arnOpts{silent: 1})
	status, asked := f.run("approve")
	arnWant(t, "status", status, "paused")
	if !strings.Contains(asked, "PENDING") || !strings.Contains(asked, "BLOCKED: le critère se contredit") {
		t.Errorf("the question does not say why nothing is delivered:\n%s", asked)
	}
}

// [ARN-012] a refused task goes back to the implementer with the gaps; the third refusal asks a human.
func TestARN012_RefusedTaskGoesBackThenAsks(t *testing.T) {
	t.Parallel()
	f := arnTrialRepo(t, arnOpts{taskKO: 1})
	status, _ := f.run("approve", "approve")
	arnWant(t, "status", status, "completed")
	arnWant(t, "implementations", facCount(f.events(), "implement un"), 2)
	if got := f.note("note", "implement", 2); !strings.Contains(got, "ecart: il manque un test") {
		t.Errorf("the second pass did not read the gaps:\n%s", got)
	}

	f = arnTrialRepo(t, arnOpts{taskKO: -1})
	status, asked := f.run("approve")
	arnWant(t, "status", status, "paused")
	arnWant(t, "reviews", facCount(f.events(), "review"), 3)
	if !strings.Contains(asked, "REFUSED") || !strings.Contains(asked, "ecart: il manque un test") {
		t.Errorf("the question does not carry the refusal:\n%s", asked)
	}
	f.nothingPublished()
}

// [ARN-013] a review that writes fails the run.
func TestARN013_ReviewThatWritesFailsTheRun(t *testing.T) {
	t.Parallel()
	f := arnTrialRepo(t, arnOpts{reviewEdit: true})
	status, _ := f.run("approve")
	arnWant(t, "status", status, "failed")
	f.nothingPublished()
}

// [ARN-014] a refused delivery goes back to the implementer with the text, and is asked again before anything is published.
func TestARN014_RefusedDeliveryGoesBackThenAsksAgain(t *testing.T) {
	t.Parallel()
	f := arnTrialRepo(t, arnOpts{})
	status, _ := f.run("approve", "reject: renomme la commande")
	arnWant(t, "status", status, "paused")
	arnWant(t, "events", f.events(), []string{
		"plan", "acceptance un", "implement un", "check", "review", "final_review", "implement un", "check", "final_review",
	})
	arnWant(t, "instruction", strings.TrimSpace(f.note("note", "implement", 2)), "renomme la commande")
	f.nothingPublished()
}

// [ARN-016] a publication the remote refuses fails the run.
func TestARN016_FailingPublicationFailsTheRun(t *testing.T) {
	t.Parallel()
	f := arnTrialRepo(t, arnOpts{publishKO: true})
	status, _ := f.run("approve", "approve")
	arnWant(t, "status", status, "failed")
	f.nothingPublished()
}
