// Package testreport reads the JUnit files a suite writes into the report folder of a pass, and attributes them to
// the suites: the second level of the summary, which test failed inside the failed suite.
package testreport

import (
	"cmp"
	"encoding/xml"
	"fmt"
	"math"
	"path"
	"strconv"
	"strings"
)

// Status of a test case.
const (
	Passed  = "passed"
	Failed  = "failed"
	Skipped = "skipped"
)

// Case is one test of a JUnit file. Detail is the failure message and output, or the reason a test was skipped.
type Case struct {
	Class      string
	Name       string
	Status     string
	DurationMS int64
	Detail     string
	// File and Line say where the test is, when the runner knows.
	File string
	Line int
}

// MaxLine caps the length of a quoted line, and of a test label: a minified bundle or a progress bar must not fill
// the summary, an annotation or a JUnit file.
const MaxLine = 300

// Truncate cuts s to n runes and marks the cut with an ellipsis.
func Truncate(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// Label names a test the way the summary prints it.
func (c Case) Label() string {
	if c.Class == "" {
		return Truncate(c.Name, MaxLine)
	}
	return Truncate(c.Class, MaxLine) + " › " + Truncate(c.Name, MaxLine)
}

// FirstLines is the first n non-blank lines of the detail, trimmed.
func (c Case) FirstLines(n int) []string {
	var out []string
	for _, line := range strings.Split(c.Detail, "\n") {
		if line = strings.TrimSpace(line); line != "" && len(out) < n {
			out = append(out, Truncate(line, MaxLine))
		}
	}
	return out
}

// Count tallies cases by status.
func Count(cases []Case) (total, failed, skipped int) {
	for _, c := range cases {
		switch c.Status {
		case Failed:
			failed++
		case Skipped:
			skipped++
		}
	}
	return len(cases), failed, skipped
}

// maxSeconds bounds a duration the XML claims: beyond it the number is not a time, and the conversion to milliseconds
// would overflow.
const maxSeconds = 1e9

// milliseconds converts a duration in seconds, 0 for one that is not a finite number in range (NaN, infinite, huge) and
// for a negative one.
func milliseconds(secs float64) int64 {
	if secs < maxSeconds { // false for NaN
		return max(0, int64(math.Round(secs*1000)))
	}
	return 0
}

// node is any JUnit element that holds suites or cases: <testsuites> and <testsuite> alike, nested at will.
type node struct {
	XMLName xml.Name
	Suites  []node `xml:"testsuite"`
	Cases   []struct {
		Name    string `xml:"name,attr"`
		Class   string `xml:"classname,attr"`
		Time    string `xml:"time,attr"`
		File    string `xml:"file,attr"`
		Line    string `xml:"line,attr"`
		Failure *mark  `xml:"failure"`
		Error   *mark  `xml:"error"`
		Skipped *mark  `xml:"skipped"`
	} `xml:"testcase"`
}

// mark is a failure, an error or a skip: a message and a body.
type mark struct {
	Message string `xml:"message,attr"`
	Body    string `xml:",chardata"`
}

// detail joins the message and the body, the message once when the body repeats it.
func (m mark) detail() string {
	msg, body := strings.TrimSpace(m.Message), strings.TrimSpace(m.Body)
	if body == "" || strings.Contains(body, msg) {
		return strings.TrimSpace(cmp.Or(body, msg))
	}
	return msg + "\n" + body
}

// Parse reads the cases of a JUnit document, whatever its shape: a <testsuites> or a bare <testsuite>, nested suites,
// failure and error elements alike counting as failures.
func Parse(data string) ([]Case, error) {
	var root node
	if err := xml.Unmarshal([]byte(data), &root); err != nil {
		return nil, fmt.Errorf("not a JUnit report: %w", err)
	}
	if n := root.XMLName.Local; n != "testsuites" && n != "testsuite" {
		return nil, fmt.Errorf("not a JUnit report: root element is <%s>", n)
	}
	return root.cases(), nil
}

func (n node) cases() []Case {
	var out []Case
	for _, c := range n.Cases {
		line, _ := strconv.Atoi(c.Line)
		secs, _ := strconv.ParseFloat(c.Time, 64)
		tc := Case{Class: c.Class, Name: c.Name, Status: Passed, DurationMS: milliseconds(secs), File: c.File, Line: line}
		switch {
		case c.Failure != nil:
			tc.Status, tc.Detail = Failed, c.Failure.detail()
		case c.Error != nil:
			tc.Status, tc.Detail = Failed, c.Error.detail()
		case c.Skipped != nil:
			tc.Status, tc.Detail = Skipped, c.Skipped.detail()
		}
		out = append(out, tc)
	}
	for _, s := range n.Suites {
		out = append(out, s.cases()...)
	}
	return out
}

// Owner is the task a report file belongs to: the file name, without .xml, is the task name with ':' written '-',
// optionally followed by '-' and anything (test-e2e-local-chromium.xml belongs to test:e2e:local). The longest
// task name wins. An empty result means the file belongs to no task.
func Owner(file string, tasks []string) string {
	base := strings.TrimSuffix(path.Base(file), ".xml")
	best := ""
	for _, t := range tasks {
		slug := strings.ReplaceAll(t, ":", "-")
		if (base == slug || strings.HasPrefix(base, slug+"-")) && len(t) > len(best) {
			best = t
		}
	}
	return best
}

// File is a report file read from the folder.
type File struct {
	Name string
	Data string
}

// Set is the tests a pass reported: by owning task, and the ones no task owns. Enabled is false when the folder held
// no file, so the summary stays at the suite level.
type Set struct {
	Enabled  bool
	ByTask   map[string][]Case
	Other    []Case
	Warnings []string
}

// Build reads the files and attributes them to the tasks. A file that cannot be read is a warning; the others are
// still used.
func Build(files []File, tasks []string) Set {
	set := empty(len(files) > 0)
	for _, f := range files {
		cases, err := Parse(f.Data)
		if err != nil {
			set.Warnings = append(set.Warnings, fmt.Sprintf("%s: %v", path.Base(f.Name), err))
			continue
		}
		if owner := Owner(f.Name, tasks); owner != "" {
			set.ByTask[owner] = append(set.ByTask[owner], cases...)
		} else {
			set.Other = append(set.Other, cases...)
		}
	}
	return set
}

// empty is a set with no case.
func empty(enabled bool) Set { return Set{Enabled: enabled, ByTask: map[string][]Case{}} }

// Source is the folder the JUnit files are read from.
type Source interface {
	// List names the .xml files of a folder, sorted; a folder that does not exist has none.
	List(dir string) ([]string, error)
	// ReadLimited returns a file of at most max bytes, and an error for a larger one.
	ReadLimited(path string, max int64) (string, error)
}

// Load reads the JUnit files of a folder and attributes them to the tasks. A folder that cannot be listed or a file
// that cannot be read is a warning, never a failure; an empty dir means no folder, a file over maxReportBytes is a warning.
func Load(src Source, dir string, tasks []string, maxReportBytes int64) Set {
	if dir == "" {
		return Set{}
	}
	names, err := src.List(dir)
	var files []File
	var warnings []string
	if err != nil {
		warnings = append(warnings, fmt.Sprintf("%s: %v", dir, err))
	}
	for _, name := range names {
		data, err := src.ReadLimited(name, maxReportBytes)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s: %v", path.Base(name), err))
			continue
		}
		files = append(files, File{Name: name, Data: data})
	}
	set := Build(files, tasks)
	set.Enabled = set.Enabled || len(warnings) > 0
	set.Warnings = append(warnings, set.Warnings...)
	return set
}
