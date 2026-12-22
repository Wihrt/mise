package acceptance

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// These tests run the real graph of .fabro/workflows/factory on a trial repository, with the five agent nodes served by
// the fake ACP agent (testdata/fake-acp-agent/agent.py) and the command nodes served by the trial repository's own
// `factory:*` mise tasks, whose verdicts are controlled. The graph's routing is what is under test.
//
// Contract read from the graph: nodes plan, acceptance, implement, task_review, review are agent nodes written on one line;
// every command node runs `mise run factory:<step>`; the run publishes with `git push origin HEAD:refs/heads/factory/<name>`.

// facOpts shapes the fake agents and the trial repository of one test.
type facOpts struct {
	slugs      []string // the tasks the plan lists (default: one task)
	planOmits  bool     // the first plan omits criterion TRY-002, the next one names it
	wrong      int      // wrong deliveries per task before the right one; -1: never a right one
	reviewEdit bool     // the review modifies a tracked file
	publishKO  bool     // the trial `factory:publish` task records its run and exits non-zero
	silent     int      // passes per task where the implementer commits nothing
	taskKO     int      // refusals of the task review per task before it approves; -1: always refuses
	taskEdit   bool     // the task review modifies a tracked file
}

type facTrial struct {
	t     *testing.T
	dir   string // the trial repository, also the origin the run publishes to
	count string // folder outside the clone where the fake scripts write their events
	env   []string
	fabro string
	// unanswered: the trial's criterion really leaves a gate unanswered (FAB-012); otherwise a gate left without an
	// answer fails the test.
	unanswered bool
}

// facAnswers is the output writer of a run: it keeps the output and, each time the run prints a new gate prompt
// (`Select:`), writes the next answer on the standard input, so that every gate reads its own line.
type facAnswers struct {
	mu       sync.Mutex
	out      bytes.Buffer
	answers  []string
	given    int
	stdin    io.WriteCloser
	prompted int
}

func (w *facAnswers) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.out.Write(p)
	w.prompted = strings.Count(w.out.String(), "Select:")
	for w.given < w.prompted && w.given < len(w.answers) {
		_, _ = io.WriteString(w.stdin, w.answers[w.given]+"\n")
		w.given++
		if w.given == len(w.answers) {
			_ = w.stdin.Close()
		}
	}
	return len(p), nil
}

func (w *facAnswers) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.out.String()
}

const facGit = "git -c user.name=fake -c user.email=fake@example.com -c commit.gpgsign=false"

// facScripts returns the fake scripts of the roles, by file name under fake/.
func facScripts(count string, o facOpts) map[string]string {
	if len(o.slugs) == 0 {
		o.slugs = []string{"un"}
	}
	omit := "0"
	if o.planOmits {
		omit = "1"
	}
	edit := ""
	if o.reviewEdit {
		edit = "echo modifie >> code.txt\n"
	}
	tedit := ""
	if o.taskEdit {
		tedit = "echo modifie >> code.txt\n"
	}
	r := strings.NewReplacer("@C@", count, "@SLUGS@", strings.Join(o.slugs, " "), "@OMIT@", omit, "@WRONG@", strconv.Itoa(o.wrong),
		"@GIT@", facGit, "@EDIT@", edit, "BQ", "`", "@SILENT@", strconv.Itoa(o.silent),
		"@TKO@", strconv.Itoa(o.taskKO), "@TEDIT@", tedit)
	scripts := map[string]string{
		"plan": `set -e
n=$(grep -c '^plan$' @C@/events || true); n=$((n+1))
echo plan >> @C@/events
ids="TRY-001 TRY-002"
if [ @OMIT@ = 1 ] && [ $n -eq 1 ]; then ids="TRY-001"; fi
mkdir -p docs/superpowers/plans
{ echo "# Plan"; echo; i=0; for s in @SLUGS@; do i=$((i+1)); printf '### Task %s: titre\n\n**Slug** BQ%sBQ, critères %s.\n\n' $i $s "$ids"; done; } > docs/superpowers/plans/plan.md
git add -A
@GIT@ commit -qm 'docs(plan): plan'
`,
		"acceptance": `set -e
slug=$(cat .git/factory-current)
n=$(grep -c "^acceptance $slug\$" @C@/events || true); n=$((n+1))
echo "acceptance $slug" >> @C@/events
mise trust -q >/dev/null 2>&1 || true
mise run factory:feedback > "@C@/feedback-acc-$slug-$n" 2>/dev/null || true
echo "$slug" > acc-$slug-$n.txt
git add -A
@GIT@ commit -qm "test($slug): acceptance"
`,
		"implement": `set -e
slug=$(cat .git/factory-current)
n=$(grep -c "^implement $slug\$" @C@/events || true); n=$((n+1))
echo "implement $slug" >> @C@/events
mise trust -q >/dev/null 2>&1 || true
mise run factory:feedback > "@C@/feedback-$slug-$n" 2>/dev/null || true
if [ $n -le @SILENT@ ]; then exit 0; fi
if [ @WRONG@ -lt 0 ] || [ $n -le @WRONG@ ]; then echo "faux $n" > code.txt; else echo "juste $slug" > code.txt; fi
git add -A
@GIT@ commit -qm "feat($slug): livraison"
`,
		"task_review": `n=$(grep -c '^task_review$' @C@/events || true); n=$((n+1))
echo task_review >> @C@/events
@TEDIT@if [ @TKO@ -lt 0 ] || [ $n -le @TKO@ ]; then echo "ecart: il manque un test pour le cas vide"; echo "REVUE KO"; else echo "REVUE OK"; fi
`,
		"review": "echo review >> @C@/events\n@EDIT@",
	}
	for name, s := range scripts {
		scripts[name] = r.Replace(s)
	}
	return scripts
}

// facMiseTasks returns the trial repository's `factory:*` tasks: small real scripts with a controlled verdict.
func facMiseTasks(count string, o facOpts) map[string]string {
	plan := `base=$(git config factory.base)
plan=$(git diff --name-only --diff-filter=A "$base" HEAD -- docs/superpowers/plans | head -1)
`
	r := strings.NewReplacer("@QG@", qg, "@C@", count)
	body := map[string]string{
		"prepare":        "spec=\"${1:-}\"\n[ -n \"$spec\" ]\ngit config factory.spec \"$spec\"\ngit fetch -q origin\ngit config factory.base origin/main\n",
		"criteria":       plan + "for id in $(grep -o 'TRY-[0-9]*' \"$(git config factory.spec)\" | sort -u); do grep -q \"$id\" \"$plan\" || { echo \"manque $id\"; exit 1; }; done\n",
		"next":           plan + "out=$(@QG@ plan next --plan \"$plan\" --base \"$base\")\necho \"$out\"\necho \"${out#NEXT }\" > .git/factory-current\n",
		"plan-done":      plan + "rc=0\n@QG@ plan next --plan \"$plan\" --base \"$base\" || rc=$?\n[ \"$rc\" -eq 1 ]\n",
		"check":          "echo check >> @C@/events\ngrep -q '^juste' code.txt\n",
		"delivered":      "slug=$(cat .git/factory-current)\n[ -z \"$(git status --porcelain)\" ] && [ \"$(git log -1 --format=%s)\" != \"test($slug): acceptance\" ]\n",
		"diagram":        "true\n",
		"review-mark":    "git config factory.tree \"$(git rev-parse 'HEAD^{tree}')\"\n",
		"review-clean":   "[ \"$(git rev-parse 'HEAD^{tree}')\" = \"$(git config factory.tree)\" ] && [ -z \"$(git status --porcelain)\" ]\n",
		"task-base":      "@QG@ factory task-base\n",
		"review-verdict": "@QG@ factory review-verdict\n",
		"review-budget":  "@QG@ factory review-budget\n",
		"feedback":       "@QG@ factory feedback\n",
		"instruct":       "@QG@ factory instruct --for \"$1\"\n",
		"publish":        "git push -q origin HEAD:refs/heads/factory/essai\n",
	}
	if o.publishKO {
		body["publish"] = "echo publish >> @C@/events\nexit 1\n"
	}
	tasks := map[string]string{}
	for name, b := range body {
		tasks[name] = "#!/usr/bin/env bash\nset -euo pipefail\n" + r.Replace(b)
	}
	return tasks
}

var facAgentLine = regexp.MustCompile(`(?m)^(\s*(?:plan|acceptance|implement|task_review|review)\s*\[.*)\]\s*$`)

// facTrialRepo builds the trial repository: a copy of the real workflow folder with its four agent nodes served by the
// fake agent, the controlled `factory:*` tasks, the fake scripts, one commit on `main`.
func facTrialRepo(t *testing.T, o facOpts) *facTrial {
	t.Helper()
	root := fabroRoot(t)
	serverDir, env := fabroServerFixture(t)
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	count := t.TempDir()
	fabroCopy(t, root, dir, ".fabro/project.toml")
	fabroCopy(t, root, dir, ".fabro/workflows/factory")

	agent, err := filepath.Abs(filepath.Join("testdata", "fake-acp-agent", "agent.py"))
	if err != nil {
		t.Fatal(err)
	}
	if wf := filepath.Join(dir, ".fabro", "workflows", "factory", "workflow.fabro"); exists(wf) {
		src := read(t, wf)
		found := 0
		src = facAgentLine.ReplaceAllStringFunc(src, func(line string) string {
			found++
			id := strings.Fields(strings.NewReplacer("[", " ", "=", " ").Replace(line))[0]
			return strings.TrimRight(line, " \t]") + `, backend="acp", acp.command="python3 ` + agent + ` ` + id + `"]`
		})
		if found != 5 {
			t.Fatalf("the workflow has %d agent node lines (plan, acceptance, implement, task_review, review), want 5", found)
		}
		write(t, wf, src)
	}

	// Offline: a fresh home makes mise wait for the network (about 40 s) on its first run in a node.
	write(t, filepath.Join(dir, "mise.toml"), "[settings]\noffline = true\n")
	write(t, filepath.Join(dir, "spec.md"), "Critères : TRY-001, TRY-002\n")
	for name, s := range facMiseTasks(count, o) {
		write(t, filepath.Join(dir, "mise-tasks", "factory", name), s)
	}
	for name, s := range facScripts(count, o) {
		write(t, filepath.Join(dir, "fake", name+".sh"), s)
	}
	git := func(args ...string) {
		t.Helper()
		full := append([]string{"-c", "user.name=test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false"}, args...)
		if code, out := run(t, dir, nil, "git", full...); code != 0 {
			t.Fatalf("git %v: exit %d\n%s", args, code, out)
		}
	}
	git("init", "-q", "-b", "main")
	git("add", "-A")
	git("commit", "-q", "-m", "chore: trial")

	// The server of the test, with the dummy key without which Fabro refuses to create a run.
	if code, out, e := runBoth(t, serverDir, env, "mise", "run", "fabro:server"); code != 0 {
		t.Fatalf("fabro:server: exit %d, want 0:\n%s%s", code, out, e)
	}
	if code, out, e := runBoth(t, serverDir, env, "mise", "exec", "--", "fabro", "secret", "set", "ANTHROPIC_API_KEY", "factice"); code != 0 {
		t.Fatalf("fabro secret set: exit %d\n%s%s", code, out, e)
	}
	code, bin, e := runBoth(t, serverDir, env, "mise", "which", "fabro")
	if code != 0 {
		t.Fatalf("mise which fabro: exit %d\n%s%s", code, bin, e)
	}
	return &facTrial{t: t, dir: dir, count: count, env: env, fabro: strings.TrimSpace(bin)}
}

var facStatus = regexp.MustCompile(`Status:\s+(SUCCEEDED|FAILED)`)

// start runs the workflow from the trial repository, bounded to 60 s, and returns the exit code, the status line (empty
// when there is none) and the whole output.
func (f *facTrial) start(autoApprove bool) (int, string, string) {
	f.t.Helper()
	return f.startWith(autoApprove, "")
}

// startWith is start with the answers of the human gates on the standard input, one letter per line.
func (f *facTrial) startWith(autoApprove bool, stdin string) (int, string, string) {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	answers := lines(strings.TrimSpace(stdin))
	if strings.TrimSpace(stdin) == "" {
		answers = nil
	}
	args := []string{"run", "factory", "--environment", "local", "--goal", "spec.md"}
	if autoApprove {
		args = append(args, "--auto-approve")
	}
	cmd := exec.CommandContext(ctx, f.fabro, args...) //nolint:gosec // G204: the binary is the pinned fabro
	in, perr := cmd.StdinPipe()
	if perr != nil {
		f.t.Fatalf("stdin pipe: %v", perr)
	}
	out := &facAnswers{answers: answers, stdin: in}
	cmd.Dir, cmd.Stdout, cmd.Stderr, cmd.Env = f.dir, out, out, append(inheritedEnv(), f.env...)
	if len(answers) == 0 {
		_ = in.Close() // empty: a human gate nobody answers ends the interview
	}
	err := cmd.Run()
	if ctx.Err() != nil {
		f.t.Fatalf("fabro run did not end within 60 s (%d gate prompts, %d answers given):\n%s", out.prompted, out.given, out.String())
	}
	code := 0
	if ee, ok := err.(*exec.ExitError); ok { //nolint:errorlint // ExitError is returned as is by Cmd.Run
		code = ee.ExitCode()
	} else if err != nil {
		f.t.Fatalf("fabro run: %v", err)
	}
	if strings.Contains(out.String(), "Interview ended without an answer") && !f.unanswered {
		f.t.Errorf("a gate was left without an answer (%d answers given for %d prompts):\n%s", out.given, out.prompted, out.String())
	}
	status := ""
	if m := facStatus.FindStringSubmatch(out.String()); m != nil {
		status = m[1]
	}
	return code, status, out.String()
}

// events returns the lines the fake scripts wrote, in order.
func (f *facTrial) events() []string {
	f.t.Helper()
	p := filepath.Join(f.count, "events")
	if !exists(p) {
		return nil
	}
	return lines(read(f.t, p))
}

func facCount(events []string, want string) int {
	n := 0
	for _, e := range events {
		if e == want {
			n++
		}
	}
	return n
}

func facIndex(events []string, want string) int {
	for i, e := range events {
		if e == want {
			return i
		}
	}
	return -1
}

// branches returns the branches the run published to the origin (the trial repository).
func (f *facTrial) branches() []string {
	f.t.Helper()
	code, out := run(f.t, f.dir, nil, "git", "branch", "--list", "--format=%(refname:short)", "factory/*")
	if code != 0 {
		f.t.Fatalf("git branch --list: exit %d\n%s", code, out)
	}
	return lines(strings.TrimSpace(out))
}

// subjects returns the commit subjects a branch carries beyond main, oldest first.
func (f *facTrial) subjects(branch string) []string {
	f.t.Helper()
	code, out := run(f.t, f.dir, nil, "git", "log", "--reverse", "--format=%s", "main.."+branch)
	if code != 0 {
		f.t.Fatalf("git log %s: exit %d\n%s", branch, code, out)
	}
	return lines(strings.TrimSpace(out))
}

// [FAB-007] a red check sends the run back to the implementation, which delivers right the second time.
func TestFAB007_RedCheckGoesBackToImplementation(t *testing.T) {
	f := facTrialRepo(t, facOpts{wrong: 1})
	_, _, out := f.start(true)
	if n := facCount(f.events(), "implement un"); n != 2 {
		t.Errorf("implementation visited %d times for the task, want 2\n%s", n, out)
	}
	branches := f.branches()
	if len(branches) == 0 {
		t.Fatalf("no branch published to the origin\n%s", out)
	}
	code, got := run(t, f.dir, nil, "git", "show", branches[0]+":code.txt")
	if code != 0 || !strings.HasPrefix(got, "juste") {
		t.Errorf("code.txt on %s = %q (exit %d), want the right code (starts with juste)", branches[0], got, code)
	}
}

// [FAB-008] a check that stays red ends the run in failure and publishes nothing.
func TestFAB008_CheckStaysRedFailsWithoutPublishing(t *testing.T) {
	f := facTrialRepo(t, facOpts{wrong: -1})
	code, status, out := f.start(true)
	if code == 0 || status != "FAILED" {
		t.Errorf("exit %d, status %q, want a failure and Status FAILED\n%s", code, status, out)
	}
	if facCount(f.events(), "implement un") == 0 {
		t.Errorf("the implementation never ran: the run did not fail at the check\n%s", out)
	}
	if b := f.branches(); len(b) != 0 {
		t.Errorf("published branches %v, want none", b)
	}
}

// [FAB-009] a plan that forgets a criterion is sent back; no task starts before the plan is complete.
func TestFAB009_IncompletePlanIsSentBack(t *testing.T) {
	f := facTrialRepo(t, facOpts{planOmits: true})
	_, _, out := f.start(true)
	ev := f.events()
	if n := facCount(ev, "plan"); n != 2 {
		t.Errorf("plan visited %d times, want 2\n%s", n, out)
	}
	first, plans := facIndex(ev, "acceptance un"), 0
	if first < 0 {
		t.Fatalf("no task started: the run did not go on after the complete plan\n%s", out)
	}
	for _, e := range ev[:first] {
		if e == "plan" {
			plans++
		}
	}
	if plans != 2 {
		t.Errorf("the first task started after %d plan visits, want it after both: %v", plans, ev)
	}
}

// [FAB-010] each task of the plan is delivered, its acceptance commit before its delivery commit, and every commit is
// accepted by the repository's own commit-msg hook (`mise run hook:commit-msg`, cocogitto).
func TestFAB010_EveryTaskIsDeliveredAcceptanceFirst(t *testing.T) {
	f := facTrialRepo(t, facOpts{slugs: []string{"un", "deux"}})
	_, _, out := f.start(true)
	branches := f.branches()
	if len(branches) == 0 {
		t.Fatalf("no branch published to the origin\n%s", out)
	}
	subjects := f.subjects(branches[0])
	index := func(want string) int {
		for i, s := range subjects {
			if strings.HasPrefix(s, want) {
				return i
			}
		}
		return -1
	}
	for _, slug := range []string{"un", "deux"} {
		acc, feat := index("test("+slug+"): acceptance"), index("feat("+slug+"):")
		if acc < 0 || feat < 0 || acc > feat {
			t.Errorf("task %s: acceptance commit at %d, delivery commit at %d, want both with acceptance first: %v", slug, acc, feat, subjects)
		}
	}
	root := fabroRoot(t)
	// cocogitto reads user.name through libgit2, which ignores GIT_CONFIG_GLOBAL: give the hook a home of its own
	// holding an identity, so the test does not depend on the machine's git identity.
	realHome, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	fallback := func(name, def string) string {
		if v := os.Getenv(name); v != "" {
			return v
		}
		return filepath.Join(realHome, def)
	}
	home := t.TempDir()
	write(t, filepath.Join(home, ".gitconfig"), "[user]\n\tname = factory\n\temail = factory@example.com\n")
	hookEnv := []string{
		"HOME=" + home,
		"XDG_CONFIG_HOME=" + home,
		"GIT_CONFIG_SYSTEM=/dev/null",
		"MISE_DATA_DIR=" + fallback("MISE_DATA_DIR", ".local/share/mise"),
		"MISE_CACHE_DIR=" + fallback("MISE_CACHE_DIR", ".cache/mise"),
		"MISE_STATE_DIR=" + fallback("MISE_STATE_DIR", ".local/state/mise"),
	}
	for _, s := range subjects {
		msg := filepath.Join(t.TempDir(), "COMMIT_EDITMSG")
		write(t, msg, s+"\n")
		if code, o, e := runBoth(t, root, hookEnv, "mise", "run", "hook:commit-msg", msg); code != 0 {
			t.Errorf("commit-msg hook refuses %q: exit %d\n%s%s", s, code, o, e)
		}
	}
}

// [FAB-011] a review that writes a file fails the run and nothing is published.
func TestFAB011_ReviewThatWritesFailsTheRun(t *testing.T) {
	f := facTrialRepo(t, facOpts{reviewEdit: true})
	code, status, out := f.start(true)
	if code == 0 || status != "FAILED" {
		t.Errorf("exit %d, status %q, want a failure and Status FAILED\n%s", code, status, out)
	}
	if facCount(f.events(), "review") == 0 {
		t.Errorf("the review never ran: the run did not fail at the review\n%s", out)
	}
	if b := f.branches(); len(b) != 0 {
		t.Errorf("published branches %v, want none", b)
	}
}

// [FAB-012] without automatic approval and with nobody to answer, no task starts and nothing is published.
func TestFAB012_NoApprovalNothingPublished(t *testing.T) {
	f := facTrialRepo(t, facOpts{})
	f.unanswered = true // the criterion: nobody answers the approval gate
	_, _, out := f.start(false)
	ev := f.events()
	if facCount(ev, "plan") == 0 {
		t.Fatalf("the plan never ran: the run did not reach the approval\n%s", out)
	}
	for _, e := range ev {
		if strings.HasPrefix(e, "acceptance") || strings.HasPrefix(e, "implement") {
			t.Errorf("a task started without approval: %v", ev)
			break
		}
	}
	if b := f.branches(); len(b) != 0 {
		t.Errorf("published branches %v, want none", b)
	}
}

// [FAB-015] a publication that fails fails the run.
func TestFAB015_FailingPublicationFailsTheRun(t *testing.T) {
	f := facTrialRepo(t, facOpts{publishKO: true})
	code, status, out := f.start(true)
	if facCount(f.events(), "publish") == 0 {
		t.Fatalf("the publication never ran: the run did not reach it\n%s", out)
	}
	if code == 0 || status != "FAILED" {
		t.Errorf("exit %d, status %q, want a failure and Status FAILED\n%s", code, status, out)
	}
}

// [FAB-024] an agent that delivers nothing leads to the arbitration gate, and sending back to the acceptance restarts the task.
func TestFAB024_NothingDeliveredLeadsToArbitrationAndBackToAcceptance(t *testing.T) {
	f := facTrialRepo(t, facOpts{silent: 1})
	_, _, out := f.start(true)
	ev := f.events()
	first := facIndex(ev, "implement un")
	if first < 0 {
		t.Fatalf("the implementation never ran\n%s", out)
	}
	again := first + 1 + facIndex(ev[first+1:], "acceptance un") // the acceptance recalled after the arbitration
	if again <= first || facCount(ev[:again], "check") != 0 {
		t.Errorf("check played before the arbitration sent the task back to the acceptance: %v", ev)
	}
	if n := facCount(ev, "acceptance un"); n != 2 {
		t.Errorf("acceptance visited %d times, want 2: %v", n, ev)
	}
	branches := f.branches()
	if len(branches) == 0 {
		t.Fatalf("no branch published to the origin\n%s", out)
	}
	n := 0
	for _, s := range f.subjects(branches[0]) {
		if strings.HasPrefix(s, "test(un): acceptance") {
			n++
		}
	}
	if n != 2 {
		t.Errorf("%d acceptance commits on %s, want 2: %v", n, branches[0], f.subjects(branches[0]))
	}
}

// [FAB-025] stopping at the arbitration gate publishes nothing.
func TestFAB025_StoppingAtArbitrationPublishesNothing(t *testing.T) {
	f := facTrialRepo(t, facOpts{silent: 1})
	_, _, out := f.startWith(false, "A\nS\n")
	ev := f.events()
	if facCount(ev, "implement un") != 1 {
		t.Fatalf("the run did not reach the arbitration after one empty implementation: %v\n%s", ev, out)
	}
	if facCount(ev, "check") != 0 {
		t.Errorf("check played: %v", ev)
	}
	if b := f.branches(); len(b) != 0 {
		t.Errorf("published branches %v, want none", b)
	}
}
