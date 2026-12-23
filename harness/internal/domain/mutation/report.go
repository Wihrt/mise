// Package mutation reads a gremlins report and judges it against the changed lines of a diff.
package mutation

import (
	"encoding/json"
	"fmt"
)

// detectedSlow is the status gremlins gives a mutant whose tests ran out of time.
const detectedSlow = "RUN TIMED OUT"

// Mutant is one mutation of the report.
type Mutant struct {
	File   string
	Line   int
	Type   string
	Status string
}

// Report is a gremlins report: its mutants and its counters.
type Report struct {
	Mutants    []Mutant
	Killed     int
	Lived      int
	NotCovered int
	NotViable  int
	TimedOut   int
	Errored    int
	Skipped    int
}

type rawReport struct {
	Files []struct {
		FileName  string `json:"file_name"`
		Mutations []struct {
			Type   string `json:"type"`
			Status string `json:"status"`
			Line   int    `json:"line"`
		} `json:"mutations"`
	} `json:"files"`
	Killed     int `json:"mutants_killed"`
	Lived      int `json:"mutants_lived"`
	NotCovered int `json:"mutants_not_covered"`
	NotViable  int `json:"mutants_not_viable"`
}

// ParseReport reads the JSON report of gremlins.
func ParseReport(data []byte) (Report, error) {
	var raw rawReport
	if err := json.Unmarshal(data, &raw); err != nil {
		return Report{}, fmt.Errorf("invalid mutation report: %w", err)
	}
	r := Report{Killed: raw.Killed, Lived: raw.Lived, NotCovered: raw.NotCovered, NotViable: raw.NotViable}
	for _, f := range raw.Files {
		for _, m := range f.Mutations {
			r.Mutants = append(r.Mutants, Mutant{File: f.FileName, Line: m.Line, Type: m.Type, Status: m.Status})
			switch m.Status {
			case "ERRORED":
				r.Errored++
			case "TIMED OUT", detectedSlow:
				r.TimedOut++
			case "SKIPPED":
				r.Skipped++
			}
		}
	}
	return r, nil
}
