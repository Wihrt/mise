package testreport

import (
	"embed"
	"errors"
	"reflect"
	"strings"
	"testing"
)

//go:embed testdata/*.xml
var samples embed.FS

func sample(t *testing.T, name string) string {
	t.Helper()
	data, err := samples.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestParseRealShapedReports(t *testing.T) {
	tests := []struct {
		file                   string
		total, failed, skipped int
		failName, failClass    string
		inDetail               string
		wantFile               string
		wantLine               int
	}{
		{"gotestsum.xml", 3, 1, 1, "TestBad", "github.com/acme/app/pkg", "bad_test.go:12: want 1, got 2", "", 0},
		{"playwright.xml", 2, 1, 0, "login › shows an error", "login.spec.ts", `Expected: "Wrong password"`, "", 0},
		{"nodetest.xml", 3, 1, 1, "subtracts", "test", "1 !== 2", "/app/math.test.js", 9},
		{"bruno.xml", 2, 1, 0, "body has an id", "Create account", "expected undefined to be a string", "", 0},
	}
	for _, tt := range tests {
		cases, err := Parse(sample(t, tt.file))
		if err != nil {
			t.Errorf("%s: %v", tt.file, err)
			continue
		}
		total, failed, skipped := Count(cases)
		if total != tt.total || failed != tt.failed || skipped != tt.skipped {
			t.Errorf("%s: counts %d/%d/%d, want %d/%d/%d", tt.file, total, failed, skipped, tt.total, tt.failed, tt.skipped)
		}
		var got Case
		for _, c := range cases {
			if c.Status == Failed {
				got = c
			}
		}
		if got.Name != tt.failName || got.Class != tt.failClass || !strings.Contains(got.Detail, tt.inDetail) || got.File != tt.wantFile || got.Line != tt.wantLine {
			t.Errorf("%s: failed case %+v", tt.file, got)
		}
	}
}

func TestParseKeepsDurationsAndTheSkipMessage(t *testing.T) {
	cases, err := Parse(sample(t, "gotestsum.xml"))
	if err != nil {
		t.Fatal(err)
	}
	if cases[1].DurationMS != 2 || cases[0].DurationMS != 0 {
		t.Errorf("durations %d, %d", cases[0].DurationMS, cases[1].DurationMS)
	}
	if cases[2].Status != Skipped || cases[2].Detail != "bad_test.go:20: not yet" {
		t.Errorf("skipped case %+v", cases[2])
	}
	if cases, _ := Parse(`<testsuite><testcase name="x" time="1.2345"/></testsuite>`); cases[0].DurationMS != 1235 {
		t.Errorf("1.2345s is %d ms", cases[0].DurationMS)
	}
}

func TestParseAcceptsABareSuiteAndNestedSuites(t *testing.T) {
	cases, err := Parse(`<testsuite name="a"><testcase name="x"/><testsuite name="b"><testcase name="y"><failure message="boom"/></testcase></testsuite></testsuite>`)
	if err != nil || len(cases) != 2 || cases[1].Status != Failed || cases[1].Detail != "boom" {
		t.Errorf("got %+v, %v", cases, err)
	}
}

func TestParseRefusesWhatIsNotJUnit(t *testing.T) {
	for name, data := range map[string]string{"empty": "", "text": "hello", "truncated": "<testsuite><testcase", "other root": "<html></html>", "json": "{}"} {
		if _, err := Parse(data); err == nil {
			t.Errorf("%s: parsed without error", name)
		}
	}
}

func TestOwner(t *testing.T) {
	tasks := []string{"test:go", "test:e2e", "test:e2e:local", "lint"}
	if got := Owner("a-b.xml", []string{"a:b", "a-b"}); got != "a:b" {
		t.Errorf("a tie must go to the first task, got %q", got)
	}
	for file, want := range map[string]string{
		"test-go.xml": "test:go", "test-e2e.xml": "test:e2e", "test-e2e-local-chromium.xml": "test:e2e:local",
		"test-e2e-chromium.xml": "test:e2e", "test-gone.xml": "", "lint.xml": "lint", "x.xml": "", "check.xml": "", "test-go": "test:go",
	} {
		if got := Owner(file, tasks); got != want {
			t.Errorf("Owner(%q) = %q, want %q", file, got, want)
		}
	}
}

func TestBuildAttributesFilesAndWarnsAboutBadOnes(t *testing.T) {
	set := Build([]File{
		{Name: "dir/test-go.xml", Data: sample(t, "gotestsum.xml")},
		{Name: "dir/bad.xml", Data: "<oops"},
		{Name: "dir/other.xml", Data: sample(t, "bruno.xml")},
		{Name: "dir/test-go-extra.xml", Data: sample(t, "nodetest.xml")},
	}, []string{"test:go"})
	if !set.Enabled {
		t.Error("not enabled")
	}
	if got := len(set.ByTask["test:go"]); got != 6 {
		t.Errorf("cases of test:go: %d, want 6 (two files)", got)
	}
	if len(set.Other) != 2 {
		t.Errorf("other cases: %d, want 2", len(set.Other))
	}
	if len(set.Warnings) != 1 || !strings.HasPrefix(set.Warnings[0], "bad.xml: ") {
		t.Errorf("warnings %q", set.Warnings)
	}
}

func TestBuildWithNoFilesIsNotEnabled(t *testing.T) {
	if set := Build(nil, []string{"a"}); set.Enabled {
		t.Error("enabled with no file")
	}
	if set := Build([]File{{Name: "bad.xml", Data: "x"}}, nil); !set.Enabled || len(set.Warnings) != 1 {
		t.Errorf("a malformed file only: %+v", set)
	}
}

func TestFirstLines(t *testing.T) {
	c := Case{Detail: "\n\n  one\n\ntwo  \nthree\nfour"}
	if got := c.FirstLines(2); strings.Join(got, "|") != "one|two" {
		t.Errorf("got %q", got)
	}
	if got := (Case{}).FirstLines(3); len(got) != 0 {
		t.Errorf("got %q", got)
	}
}

func TestLabel(t *testing.T) {
	if got := (Case{Class: "pkg", Name: "TestX"}).Label(); got != "pkg › TestX" {
		t.Errorf("got %q", got)
	}
	if got := (Case{Name: "TestX"}).Label(); got != "TestX" {
		t.Errorf("got %q", got)
	}
}

func TestFirstLinesAndLabelCapTheLineLength(t *testing.T) {
	long := strings.Repeat("é", 5_000_000)
	c := Case{Class: long, Name: "n", Detail: long + "\nshort"}
	lines := c.FirstLines(2)
	if len(lines) != 2 || len([]rune(lines[0])) != MaxLine+1 || !strings.HasSuffix(lines[0], "…") || lines[1] != "short" {
		t.Errorf("first lines: %d, first %d runes", len(lines), len([]rune(lines[0])))
	}
	if label := c.Label(); len([]rune(label)) > 2*MaxLine+4 || !strings.Contains(label, " › n") {
		t.Errorf("label has %d runes", len([]rune(label)))
	}
	if got := Truncate(strings.Repeat("y", MaxLine), MaxLine); len([]rune(got)) != MaxLine {
		t.Error("a line of exactly the cap was cut")
	}
}

// [RES-029]
func TestParseClampsDurationsThatAreNotAFiniteNonNegativeNumber(t *testing.T) {
	for _, secs := range []string{"Inf", "-Inf", "NaN", "1e400", "-3", "1e300", "1e9", "abc", ""} {
		cases, err := Parse(`<testsuite><testcase name="x" time="` + secs + `"/></testsuite>`)
		if err != nil || len(cases) != 1 || cases[0].DurationMS != 0 {
			t.Errorf("time=%q: %+v, %v", secs, cases, err)
		}
	}
}

type fakeSource struct {
	names    []string
	listErr  error
	files    map[string]string
	maxSeen  int64
	readFail map[string]error
}

func (f *fakeSource) List(string) ([]string, error) { return f.names, f.listErr }

func (f *fakeSource) ReadLimited(p string, max int64) (string, error) {
	f.maxSeen = max
	if err := f.readFail[p]; err != nil {
		return "", err
	}
	return f.files[p], nil
}

func TestLoadWithNoDirIsDisabledAndReadsNothing(t *testing.T) {
	src := &fakeSource{listErr: errors.New("must not be listed"), names: []string{"a.xml"}}
	set := Load(src, "", []string{"test:go"}, 10)
	if set.Enabled || len(set.Warnings) != 0 || len(set.ByTask) != 0 || len(set.Other) != 0 {
		t.Errorf("set %+v", set)
	}
}

func TestLoadOfAFolderWithNoFileIsDisabledWithoutWarning(t *testing.T) {
	set := Load(&fakeSource{}, "reports", []string{"test:go"}, 10)
	if set.Enabled || len(set.Warnings) != 0 {
		t.Errorf("set %+v", set)
	}
}

func TestLoadOfAFolderThatCannotBeListedWarnsAndStaysEnabled(t *testing.T) {
	set := Load(&fakeSource{listErr: errors.New("denied")}, "reports", nil, 10)
	if !set.Enabled {
		t.Error("not enabled")
	}
	if len(set.Warnings) != 1 || set.Warnings[0] != "reports: denied" {
		t.Errorf("warnings %q", set.Warnings)
	}
}

func TestLoadAttributesReadableFilesAndWarnsAboutTheOthers(t *testing.T) {
	src := &fakeSource{
		names: []string{"d/bad.xml", "d/test-go.xml", "d/big.xml", "d/other.xml"},
		files: map[string]string{
			"d/test-go.xml": sample(t, "gotestsum.xml"),
			"d/other.xml":   sample(t, "bruno.xml"),
		},
		readFail: map[string]error{
			"d/bad.xml": errors.New("unreadable"),
			"d/big.xml": errors.New("too large"),
		},
	}
	set := Load(src, "d", []string{"test:go"}, 4096)
	if src.maxSeen != 4096 {
		t.Errorf("limit passed %d, want 4096", src.maxSeen)
	}
	if !set.Enabled {
		t.Error("not enabled")
	}
	if got := len(set.ByTask["test:go"]); got != 3 {
		t.Errorf("cases of test:go: %d, want 3", got)
	}
	if len(set.Other) != 2 {
		t.Errorf("other cases: %d, want 2", len(set.Other))
	}
	want := []string{"bad.xml: unreadable", "big.xml: too large"}
	if !reflect.DeepEqual(set.Warnings, want) {
		t.Errorf("warnings %q, want %q", set.Warnings, want)
	}
}

func TestLoadPutsItsWarningsBeforeTheOnesOfBuild(t *testing.T) {
	src := &fakeSource{
		names:    []string{"d/a.xml", "d/malformed.xml"},
		files:    map[string]string{"d/malformed.xml": "<oops"},
		readFail: map[string]error{"d/a.xml": errors.New("unreadable")},
		listErr:  errors.New("partial"),
	}
	set := Load(src, "d", nil, 10)
	if len(set.Warnings) != 3 || set.Warnings[0] != "d: partial" || set.Warnings[1] != "a.xml: unreadable" ||
		!strings.HasPrefix(set.Warnings[2], "malformed.xml: ") {
		t.Errorf("warnings %q", set.Warnings)
	}
}

func TestLoadOfOneUnreadableFileIsEnabled(t *testing.T) {
	src := &fakeSource{names: []string{"d/a.xml"}, readFail: map[string]error{"d/a.xml": errors.New("x")}}
	if set := Load(src, "d", nil, 10); !set.Enabled || len(set.Warnings) != 1 {
		t.Errorf("set %+v", set)
	}
}
