// Package tooling says what a repository must be equipped with, from what its
// stack.toml declares, and how the audit reports it.
package tooling

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Wihrt/mise/harness/internal/domain/catalog"
)

// Need is a kind of test or check a repository can be required to have.
type Need string

// The known needs. The catalogue requires unit, architecture, acceptance, mutation, vuln, secrets and sast; the others are reserved.
const (
	Unit         Need = "unit"
	Architecture Need = "architecture"
	Acceptance   Need = "acceptance"
	Mutation     Need = "mutation"
	API          Need = "api"
	UI           Need = "ui"
	Load         Need = "load"
	SAST         Need = "sast"
	DAST         Need = "dast"
	Deadcode     Need = "deadcode"
	Vuln         Need = "vuln"
	Secrets      Need = "secrets"
)

var knownNeeds = []Need{Unit, Architecture, Acceptance, Mutation, API, UI, Load, SAST, DAST, Deadcode, Vuln, Secrets}

// Closed values of the [project] keys.
var (
	layouts = []string{"single", "monorepo"}
	exposes = []string{"api", "ui", "worker"}
)

// Entry is a [tests.<tool>.<need>] table: the mise task that fills the need, and the
// informative tool behind it. Tool never changes an audit result.
type Entry struct {
	Task string
	Tool string
}

// CI is the name under which [exceptions.ci] dispenses the CI from running check.
const CI = "ci"

// Tests is the name under which [exceptions.tests] dispenses a suite or a skipped test from the tests gate.
const Tests = "tests"

// Bodies is the name under which [exceptions.bodies] dispenses a function the bodies gate cannot judge.
const Bodies = "bodies"

// Complexity is the name under which [exceptions.complexity] dispenses a function from the complexity gate.
const Complexity = "complexity"

// CheckException is the key of the [exceptions.ci] table.
const CheckException Need = "check"

// Declaration is the content of a stack.toml. Tests and Exceptions are keyed by the
// tool that requires the need, then by the need.
type Declaration struct {
	Tools       []string
	Layout      string
	Exposes     []string
	LegacyTasks []string
	Tests       map[string]map[Need]Entry
	Exceptions  map[string]map[Need]string
}

// Validate refuses an unknown value or key, a need declared under a tool that is not listed,
// and an exception for a need that the tool does not require.
func (d Declaration) Validate() error {
	if err := d.validateTools(); err != nil {
		return err
	}
	if !slices.Contains(layouts, d.Layout) {
		return fmt.Errorf("layout %q unknown, want one of %v", d.Layout, layouts)
	}
	if err := oneOf("exposes", d.Exposes, exposes); err != nil {
		return err
	}
	for _, id := range slices.Sorted(maps.Keys(d.Tests)) {
		if !slices.Contains(d.Tools, id) {
			return fmt.Errorf("[tests.%s]: %s is not in tools", id, id)
		}
		for _, need := range slices.Sorted(maps.Keys(d.Tests[id])) {
			if !slices.Contains(knownNeeds, need) {
				return fmt.Errorf("[tests.%s.%s]: unknown need", id, need)
			}
		}
	}
	for _, id := range slices.Sorted(maps.Keys(d.Exceptions)) {
		for _, need := range slices.Sorted(maps.Keys(d.Exceptions[id])) {
			if err := d.validateException(id, need); err != nil {
				return err
			}
		}
	}
	return nil
}

func (d Declaration) validateException(id string, need Need) error {
	switch id {
	case CI:
		if need != CheckException {
			return fmt.Errorf("[exceptions.ci]: %s: unknown need", need)
		}
	case Tests, Bodies, Complexity: // the keys are `<task>` or `<task> <test>`, `<file> <function>`: free
	default:
		if !slices.Contains(d.Tools, id) {
			return fmt.Errorf("[exceptions.%s.%s]: %s is not in tools", id, need, id)
		}
		if !slices.Contains(knownNeeds, need) {
			return fmt.Errorf("[exceptions.%s]: %s: unknown need", id, need)
		}
		if !requires(id, need) {
			return fmt.Errorf("stale exception: %s does not require %s", id, need)
		}
	}
	if strings.TrimSpace(d.Exceptions[id][need]) == "" {
		return fmt.Errorf("[exceptions.%s]: %s: a reason is required", id, need)
	}
	return nil
}

// requires tells whether the catalogue entry of the tool lists the need.
func requires(id string, need Need) bool {
	tool, _ := catalog.Lookup(id)
	return slices.Contains(tool.Needs, string(need))
}

func oneOf(key string, values, closed []string) error {
	for _, v := range values {
		if !slices.Contains(closed, v) {
			return fmt.Errorf("%s: %q unknown, want one of %v", key, v, closed)
		}
	}
	return nil
}

func (d Declaration) validateTools() error {
	for i, id := range d.Tools {
		if _, ok := catalog.Lookup(id); !ok {
			return fmt.Errorf("tools: %q unknown", id)
		}
		if slices.Contains(d.Tools[:i], id) {
			return fmt.Errorf("tools: %q listed twice", id)
		}
	}
	return nil
}
