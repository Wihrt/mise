package evidence

import (
	"maps"
	"slices"
	"strings"

	"github.com/Wihrt/mise/harness/internal/domain/testreport"
)

// Kinds of finding about skipped tests and their exceptions.
const (
	Skipped = "SKIPPED"
	Stale   = "STALE EXCEPTION"
)

// Exceptions are the [exceptions.tests] of a stack.toml: the key is `<task>` or `<task> <test>`, the value the reason.
// A key `<task> <test>` covers the SKIPPED finding of that test; a key `<task>` covers NOT RUN, NO REPORT and NO TESTS
// of that suite, never a SKIPPED.
type Exceptions map[string]string

// Skips are the skipped tests of the suites, in the order of the suites then of the report.
func Skips(tests testreport.Set, suites []string) []Finding {
	var out []Finding
	for _, suite := range suites {
		for _, c := range tests.ByTask[suite] {
			if c.Status == testreport.Skipped {
				out = append(out, Finding{Kind: Skipped, Subject: suite, Detail: c.Name})
			}
		}
	}
	return out
}

// key is the exception that covers the finding.
func key(f Finding) string {
	if f.Kind == Skipped {
		return f.Subject + " " + f.Detail
	}
	return f.Subject
}

// Excuse removes the findings an exception covers; one without a reason covers nothing. With full, it adds one STALE EXCEPTION per exception that covered
// nothing, in sorted key order: a normal pass does not run every suite, so it cannot tell.
func Excuse(findings []Finding, ex Exceptions, full bool) []Finding {
	used := map[string]bool{}
	var out []Finding
	for _, f := range findings {
		if reason, ok := ex[key(f)]; ok {
			used[key(f)] = true
			if strings.TrimSpace(reason) != "" {
				continue
			}
		}
		out = append(out, f)
	}
	if full {
		for _, k := range slices.Sorted(maps.Keys(ex)) {
			if !used[k] {
				out = append(out, Finding{Kind: Stale, Subject: k})
			}
		}
	}
	return out
}
