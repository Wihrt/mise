package checkreport

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain/testreport"
)

// passLog is what `mise run --jobs 1` prints for a pass of three suites where b depends on up: a header line per
// task, in colour on a terminal, then the output of the task, then mise's own trailer.
const passLog = "[a] $ /repo/mise-tasks/a\n" +
	"a is fine\n" +
	"[up] $ /repo/mise-tasks/up\n" +
	"UP-out\n" +
	"[b] $ /repo/mise-tasks/b\n" +
	"one\ntwo\nthree\nfour\n" +
	"\x1b[31merror TS2322\x1b[0m: bad type\r\n" +
	"\n\n" +
	"Finished in 38.5ms\n" +
	"ERROR 1 task(s) failed:\n" +
	"[b] exited with status 3\n" +
	"[b] ERROR task failed\n"

func tailsOf(t *testing.T, log string, n int) map[string][]string {
	t.Helper()
	r := mustParse(t, redReport).WithTails(log, n)
	out := map[string][]string{}
	for _, task := range r.Tasks {
		out[task.Name] = task.Tail
	}
	return out
}

func TestWithTailsKeepsTheEndOfTheFailedSuiteOwnOutput(t *testing.T) {
	got := tailsOf(t, passLog, 3)
	if want := "three|four|error TS2322: bad type"; strings.Join(got["b"], "|") != want {
		t.Errorf("tail of b = %q, want %q", got["b"], want)
	}
	if got["a"] != nil || got["up"] != nil {
		t.Errorf("a passed task got a tail: %q", got)
	}
}

func TestWithTailsDoesNotMixTheOutputOfADependencyOrOfMise(t *testing.T) {
	got := strings.Join(tailsOf(t, passLog, 30)["b"], "|")
	for _, bad := range []string{"UP-out", "a is fine", "Finished in", "ERROR 1 task", "exited with status", "$ /repo"} {
		if strings.Contains(got, bad) {
			t.Errorf("the tail of b holds %q: %s", bad, got)
		}
	}
	if !strings.HasPrefix(got, "one|two") {
		t.Errorf("the tail of b lost its beginning: %s", got)
	}
}

func TestWithTailsHandlesDependencyLinesInterleavedWithTheSuite(t *testing.T) {
	log := "[b] $ x\nb1\n[up] $ y\nup1\n[b] $ z\nb2\nFinished in 1ms\n"
	if got := strings.Join(tailsOf(t, log, 30)["b"], "|"); got != "b1|b2" {
		t.Errorf("got %q", got)
	}
}

func TestWithTailsOfASuiteWithNoOutputOrNoLog(t *testing.T) {
	if got := tailsOf(t, "[b] $ x\nFinished in 1ms\n", 5)["b"]; len(got) != 0 {
		t.Errorf("tail of a silent suite: %q", got)
	}
	if got := tailsOf(t, "", 5)["b"]; len(got) != 0 {
		t.Errorf("tail without a log: %q", got)
	}
	if got := tailsOf(t, "no header here\nat all\n", 5)["b"]; len(got) != 0 {
		t.Errorf("lines before any task header were attributed: %q", got)
	}
}

// [RES-029]
func TestWithTailsTruncatesVeryLongLinesAndKeepsAllLinesWhenNIsLarge(t *testing.T) {
	long := strings.Repeat("x", 1000)
	got := tailsOf(t, "[b] $ x\n"+long+"\nshort\n", 30)["b"]
	if len(got) != 2 || len([]rune(got[0])) != maxTailLine+1 || !strings.HasSuffix(got[0], "…") || got[1] != "short" {
		t.Errorf("got %d lines, first %d runes", len(got), len([]rune(got[0])))
	}
}

func TestStripANSI(t *testing.T) {
	for in, want := range map[string]string{
		"\x1b[34m\x1b[1m[sa]\x1b[0m ok": "[sa] ok", "plain": "plain", "a\x1b[2K\x1b[1Gb": "ab", "cr\r": "cr",
	} {
		if got := StripANSI(in); got != want {
			t.Errorf("StripANSI(%q) = %q, want %q", in, got, want)
		}
	}
}

func tailed() Report {
	r := mustParse(&testing.T{}, redReport)
	r.Tasks[2].Tail = []string{"error TS2322: bad type", "second"}
	return r
}

func TestTableShowsTheTailOfAFailedSuiteWithoutTestDetail(t *testing.T) {
	for name, tests := range map[string]testreport.Set{
		"no folder":   {},
		"no file":     {Enabled: true, ByTask: map[string][]testreport.Case{"a": {{Name: "t", Status: testreport.Passed}}}},
		"no failures": {Enabled: true, ByTask: map[string][]testreport.Case{"b": {{Name: "t", Status: testreport.Passed}}}},
	} {
		got := Table(tailed(), "full", nil, tests)
		if !strings.Contains(got, "  last 2 lines of its output:\n    | error TS2322: bad type\n    | second\n") {
			t.Errorf("%s: no tail in\n%s", name, got)
		}
	}
}

func TestTableShowsNoTailWhenTheReportNamesTheFailedTests(t *testing.T) {
	got := Table(tailed(), "full", nil, detail())
	if strings.Contains(got, "TS2322") || strings.Contains(got, "last 2 lines") {
		t.Errorf("tail doubled the test list:\n%s", got)
	}
}

func TestMarkdownShowsTheTailInDetailsOnlyWhenNoTestFailed(t *testing.T) {
	got := Markdown(tailed(), "full", nil, testreport.Set{})
	if !strings.Contains(got, "<details><summary>Output of b (last 2 lines)</summary>") || !strings.Contains(got, "error TS2322: bad type") {
		t.Errorf("no tail:\n%s", got)
	}
	if got := Markdown(tailed(), "full", nil, detail()); strings.Contains(got, "TS2322") {
		t.Errorf("tail doubled the test list:\n%s", got)
	}
}

func TestJUnitCarriesTheTailAsTheBodyOfTheFailure(t *testing.T) {
	got := JUnit(tailed(), "full")
	if !strings.Contains(got, `<failure message="exit 3">error TS2322: bad type&#xA;second</failure>`) {
		t.Errorf("got\n%s", got)
	}
	if strings.Contains(JUnit(mustParse(t, redReport), "full"), "TS2322") {
		t.Error("a tail from nowhere")
	}
}

func TestTailsAreCappedByN(t *testing.T) {
	var b strings.Builder
	b.WriteString("[b] $ x\n")
	for i := range 100 {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	got := tailsOf(t, b.String(), 30)["b"]
	if len(got) != 30 || got[0] != "line 70" || got[29] != "line 99" {
		t.Errorf("got %d lines from %q to %q", len(got), got[0], got[len(got)-1])
	}
}

func TestWithTailsSeesATrailerOnTheFirstLine(t *testing.T) {
	if got := tailsOf(t, "Finished in 1ms\n[b] $ x\nfoo\n", 5)["b"]; len(got) != 0 {
		t.Errorf("got %q", got)
	}
}

func TestWithTailsKeepsALineOfExactlyTheCap(t *testing.T) {
	exact := strings.Repeat("y", maxTailLine)
	if got := tailsOf(t, "[b] $ x\n"+exact+"\n", 5)["b"]; len(got) != 1 || got[0] != exact {
		t.Errorf("got %q", got)
	}
}
