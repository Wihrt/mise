package evidence

import (
	"slices"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain/testreport"
)

func TestSkipsNamesTheSkippedTestsOfTheSuites(t *testing.T) {
	set := junit(map[string][]testreport.Case{
		"test:a": {{Name: "T1", Status: testreport.Passed}, {Name: "T2", Status: testreport.Skipped}, {Name: "T3", Status: testreport.Failed}},
		"test:b": {{Name: "T4", Status: testreport.Skipped}},
		"test:c": {{Name: "T5", Status: testreport.Skipped}},
	})
	got := lines(Skips(set, []string{"test:a", "test:b"}))
	if want := []string{"SKIPPED test:a T2", "SKIPPED test:b T4"}; !slices.Equal(got, want) {
		t.Errorf("Skips = %v, want %v", got, want)
	}
}

func TestExcuseARemovesWhatAnExceptionCovers(t *testing.T) {
	findings := []Finding{
		{Kind: Skipped, Subject: "test:a", Detail: "T2"},
		{Kind: Skipped, Subject: "test:a", Detail: "T2"},
		{Kind: Skipped, Subject: "test:a", Detail: "T3"},
		{Kind: NotRun, Subject: "test:b"},
		{Kind: NoReport, Subject: "test:c"},
		{Kind: NoTests, Subject: "test:d"},
	}
	ex := Exceptions{"test:a T2": "no service", "test:b": "r", "test:c": "r", "test:d": "r"}
	got := lines(Excuse(findings, ex, true))
	if want := []string{"SKIPPED test:a T3"}; !slices.Equal(got, want) {
		t.Errorf("Excuse = %v, want %v", got, want)
	}
}

func TestExcuseASuiteExceptionDoesNotCoverASkippedTest(t *testing.T) {
	findings := []Finding{{Kind: Skipped, Subject: "test:a", Detail: "T2"}}
	got := lines(Excuse(findings, Exceptions{"test:a": "r"}, false))
	if want := []string{"SKIPPED test:a T2"}; !slices.Equal(got, want) {
		t.Errorf("Excuse = %v, want %v", got, want)
	}
}

func TestExcuseATestExceptionDoesNotCoverASuiteFinding(t *testing.T) {
	findings := []Finding{{Kind: NoTests, Subject: "test:a"}}
	got := lines(Excuse(findings, Exceptions{"test:a T2": "r"}, false))
	if want := []string{"NO TESTS test:a"}; !slices.Equal(got, want) {
		t.Errorf("Excuse = %v, want %v", got, want)
	}
}

func TestExcuseNamesTheStaleExceptionsInFullOnly(t *testing.T) {
	ex := Exceptions{"test:z": "r", "test:a T2": "r", "test:b": "r"}
	findings := []Finding{{Kind: NotRun, Subject: "test:b"}}
	got := lines(Excuse(findings, ex, true))
	if want := []string{"STALE EXCEPTION test:a T2", "STALE EXCEPTION test:z"}; !slices.Equal(got, want) {
		t.Errorf("full: Excuse = %v, want %v", got, want)
	}
	if got := Excuse(findings, ex, false); len(got) != 0 {
		t.Errorf("normal: Excuse = %v, want none", got)
	}
}

func TestAnExceptionWithoutAReasonExcusesNothing(t *testing.T) {
	findings := []Finding{{Kind: NoReport, Subject: "test:a"}}
	got := Excuse(findings, Exceptions{"test:a": " "}, true)
	if len(got) != 1 || got[0].Kind != NoReport {
		t.Errorf("%v", got)
	}
}
