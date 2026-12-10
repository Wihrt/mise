package checkreport

import (
	"encoding/xml"
	"fmt"
	"strings"
)

// junitSuites, junitSuite, junitCase and junitMark are the JUnit XML GitLab reads through artifacts:reports:junit.
type junitSuites struct {
	XMLName xml.Name   `xml:"testsuites"`
	Suite   junitSuite `xml:"testsuite"`
}

type junitSuite struct {
	XMLName  xml.Name    `xml:"testsuite"`
	Name     string      `xml:"name,attr"`
	Tests    int         `xml:"tests,attr"`
	Failures int         `xml:"failures,attr"`
	Skipped  int         `xml:"skipped,attr"`
	Time     string      `xml:"time,attr"`
	Cases    []junitCase `xml:"testcase"`
}

type junitCase struct {
	Name    string     `xml:"name,attr"`
	Time    string     `xml:"time,attr"`
	Failure *junitMark `xml:"failure"`
	Skipped *junitMark `xml:"skipped"`
}

type junitMark struct {
	Message string `xml:"message,attr"`
	Body    string `xml:",chardata"`
}

// seconds is a duration in milliseconds as JUnit writes it; a task that did not run took none.
func seconds(ms *int64) string {
	if ms == nil {
		return "0.000"
	}
	return fmt.Sprintf("%d.%03d", *ms/1000, *ms%1000)
}

// toCase maps a task: a failure fails, passed and cached tasks pass, every other status (skipped, not_run,
// cancelled, one a later mise adds) is reported as skipped with the status kept in the message.
func (t Task) toCase() junitCase {
	c := junitCase{Name: t.Name, Time: seconds(t.DurationMS)}
	switch t.Status {
	case Failed:
		msg := Failed
		if t.ExitCode != nil {
			msg = fmt.Sprintf("exit %d", *t.ExitCode)
		}
		c.Failure = &junitMark{Message: msg, Body: strings.Join(t.Tail, "\n")}
	case "passed", "cached":
	default:
		c.Skipped = &junitMark{Message: t.Status}
	}
	return c
}

// JUnit is the report as a JUnit XML document: one suite named after the level, one test case per task.
func JUnit(r Report, level string) string {
	s := junitSuite{Name: "check " + level, Tests: len(r.Tasks), Time: seconds(&r.DurationMS)}
	for _, t := range r.Tasks {
		c := t.toCase()
		if c.Failure != nil {
			s.Failures++
		}
		if c.Skipped != nil {
			s.Skipped++
		}
		s.Cases = append(s.Cases, c)
	}
	data, _ := xml.Marshal(junitSuites{Suite: s}) // plain strings and ints always encode
	return xml.Header + string(data) + "\n"
}
