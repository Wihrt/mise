package acceptance

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

type mutant struct {
	file   string
	typ    string
	status string
	line   int
}

// gremlinsReport writes a report in the shape of gremlins 0.6.0 and returns its path.
func gremlinsReport(t *testing.T, ms ...mutant) string {
	t.Helper()
	var order []string
	byFile := map[string][]string{}
	for _, m := range ms {
		if _, ok := byFile[m.file]; !ok {
			order = append(order, m.file)
		}
		byFile[m.file] = append(byFile[m.file], fmt.Sprintf(
			`{"type":%q,"status":%q,"line":%d,"column":5}`, m.typ, m.status, m.line))
	}
	var fs []string
	for _, f := range order {
		fs = append(fs, fmt.Sprintf(`{"file_name":%q,"mutations":[%s]}`, f, strings.Join(byFile[f], ",")))
	}
	path := filepath.Join(t.TempDir(), "mutation-go.json")
	write(t, path, fmt.Sprintf(`{"files":[%s],"test_efficacy":0,"mutations_coverage":0,`+
		`"mutants_total":%d,"mutants_killed":0,"mutants_lived":0,"mutants_not_viable":0,`+
		`"mutants_not_covered":0,"elapsed_time":1.5}`, strings.Join(fs, ","), len(ms)))
	return path
}

// goSource returns a Go file of 20 lines in which `changed` lines carry a marker.
func goSource(marker string, changed ...int) string {
	hit := map[int]bool{}
	for _, c := range changed {
		hit[c] = true
	}
	var b strings.Builder
	b.WriteString("package pkg\n")
	for i := 2; i <= 20; i++ {
		if hit[i] {
			fmt.Fprintf(&b, "// %s\n", marker)
		} else {
			fmt.Fprintf(&b, "// line %d\n", i)
		}
	}
	return b.String()
}

// moduleWithChange returns a repo whose HEAD changes the given lines of pkg/a.go, and its base commit.
func moduleWithChange(t *testing.T, changed ...int) (*repo, string) {
	t.Helper()
	r := newRepo(t)
	base := r.commit(files{"go.mod": "module example.com/m\n\ngo 1.22\n", "pkg/a.go": goSource("old")}, "base")
	r.commit(files{"pkg/a.go": goSource("new", changed...)}, "change")
	return r, base
}

func gateMutation(t *testing.T, args ...string) (int, string) {
	t.Helper()
	code, out, errOut := runBoth(t, t.TempDir(), nil, harness, append([]string{"gate", "mutation"}, args...)...)
	return code, out + errOut
}

// [PMU-001]
func TestPMU001_SkippedMutantOnChangedLineFails(t *testing.T) {
	r, base := moduleWithChange(t, 12)
	report := gremlinsReport(t, mutant{"pkg/a.go", "CONDITIONALS_NEGATION", "SKIPPED", 12})
	code, out := gateMutation(t, "--report", report, "--base", base, "--repo", r.dir)
	with(t, out, "SKIPPED ON CHANGED LINE pkg/a.go:12")
	if got := last(out); got != "FAIL" {
		t.Errorf("last line = %q, want FAIL\n%s", got, out)
	}
	if code != 1 {
		t.Errorf("exit %d, want 1\n%s", code, out)
	}
}

// [PMU-002]
func TestPMU002_DiffWithoutMutableLinePasses(t *testing.T) {
	r, base := moduleWithChange(t, 3)
	report := gremlinsReport(t,
		mutant{"pkg/a.go", "CONDITIONALS_NEGATION", "SKIPPED", 12},
		mutant{"pkg/a.go", "ARITHMETIC_BASE", "SKIPPED", 15})
	code, out := gateMutation(t, "--report", report, "--base", base, "--repo", r.dir)
	if got := last(out); got != "PASS" {
		t.Errorf("last line = %q, want PASS\n%s", got, out)
	}
	if code != 0 {
		t.Errorf("exit %d, want 0\n%s", code, out)
	}
}

// [PMU-003]
func TestPMU003_LivedAndNotCoveredAreRefusedAndNamed(t *testing.T) {
	report := gremlinsReport(t,
		mutant{"pkg/a.go", "CONDITIONALS_NEGATION", "LIVED", 7},
		mutant{"pkg/b.go", "ARITHMETIC_BASE", "NOT COVERED", 3})
	r, base := moduleWithChange(t, 3)
	for name, args := range map[string][]string{
		"without base": {"--report", report},
		"with base":    {"--report", report, "--base", base, "--repo", r.dir},
	} {
		t.Run(name, func(t *testing.T) {
			code, out := gateMutation(t, args...)
			with(t, out, "LIVED pkg/a.go:7", "NOT COVERED pkg/b.go:3")
			if got := last(out); got != "FAIL" {
				t.Errorf("last line = %q, want FAIL\n%s", got, out)
			}
			if code != 1 {
				t.Errorf("exit %d, want 1\n%s", code, out)
			}
		})
	}
}

// [PMU-004]
func TestPMU004_MissingReportIsAnError(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "absent.json")
	code, out := gateMutation(t, "--report", missing)
	hasError := false
	for _, l := range lines(out) {
		if strings.HasPrefix(l, "ERROR:") {
			hasError = true
		}
	}
	if !hasError {
		t.Errorf("no line starts with ERROR:\n%s", out)
	}
	if got := last(out); got != "FAIL" {
		t.Errorf("last line = %q, want FAIL\n%s", got, out)
	}
	if code != 2 {
		t.Errorf("exit %d, want 2\n%s", code, out)
	}
}
