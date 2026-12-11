package acceptance

import (
	"strings"
	"testing"
)

// [GRM-001]
func TestGRM001_ErroredMutantOnChangedLineFails(t *testing.T) {
	r, base := moduleWithChange(t, 12)
	report := gremlinsReport(t, mutant{"pkg/a.go", "CONDITIONALS_NEGATION", "ERRORED", 12})
	code, out := gateMutation(t, "--report", report, "--base", base, "--repo", r.dir)
	with(t, out, "ERRORED pkg/a.go:12 CONDITIONALS_NEGATION")
	found := false
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "MUTANTS") {
			found = true
			if !strings.Contains(l, "errored=1") {
				t.Errorf("MUTANTS line %q lacks errored=1\n%s", l, out)
			}
		}
	}
	if !found {
		t.Errorf("no MUTANTS line\n%s", out)
	}
	if got := last(out); got != "FAIL" {
		t.Errorf("last line = %q, want FAIL\n%s", got, out)
	}
	if code != 1 {
		t.Errorf("exit %d, want 1\n%s", code, out)
	}
}

// [GRM-002]
func TestGRM002_TimedOutMutantOnChangedLineFails(t *testing.T) {
	r, base := moduleWithChange(t, 12)
	report := gremlinsReport(t, mutant{"pkg/a.go", "CONDITIONALS_NEGATION", "TIMED OUT", 12})
	code, out := gateMutation(t, "--report", report, "--base", base, "--repo", r.dir)
	with(t, out, "TIMED OUT pkg/a.go:12 CONDITIONALS_NEGATION")
	if got := last(out); got != "FAIL" {
		t.Errorf("last line = %q, want FAIL\n%s", got, out)
	}
	if code != 1 {
		t.Errorf("exit %d, want 1\n%s", code, out)
	}
}

// [GRM-003]
func TestGRM003_ErroredAndTimedOutOffChangedLinesCountOnlyInFullRun(t *testing.T) {
	report := gremlinsReport(t,
		mutant{"pkg/a.go", "CONDITIONALS_NEGATION", "ERRORED", 12},
		mutant{"pkg/a.go", "ARITHMETIC_BASE", "TIMED OUT", 15})
	r, base := moduleWithChange(t, 3)

	code, out := gateMutation(t, "--report", report, "--base", base, "--repo", r.dir)
	if got := last(out); got != "PASS" {
		t.Errorf("with base: last line = %q, want PASS\n%s", got, out)
	}
	if code != 0 {
		t.Errorf("with base: exit %d, want 0\n%s", code, out)
	}

	code, out = gateMutation(t, "--report", report)
	with(t, out, "ERRORED")
	with(t, out, "TIMED OUT")
	if got := last(out); got != "FAIL" {
		t.Errorf("without base: last line = %q, want FAIL\n%s", got, out)
	}
	if code != 1 {
		t.Errorf("without base: exit %d, want 1\n%s", code, out)
	}
}
