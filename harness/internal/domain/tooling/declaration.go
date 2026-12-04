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

// Entry is a [tests.<need>] table: the mise task that fills the need, and the
// informative tool behind it. Tool never changes an audit result.
type Entry struct {
	Task string
	Tool string
}

// Declaration is the content of a stack.toml.
type Declaration struct {
	Tools       []string
	Layout      string
	Exposes     []string
	LegacyTasks []string
	Tests       map[Need]Entry
	Exceptions  map[Need]string
}

// Validate refuses an unknown value or key, and an exception for a need that is not required.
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
	for _, need := range slices.Sorted(maps.Keys(d.Tests)) {
		if !slices.Contains(knownNeeds, need) {
			return fmt.Errorf("[tests.%s]: unknown need", need)
		}
	}
	for _, need := range slices.Sorted(maps.Keys(d.Exceptions)) {
		if !slices.Contains(knownNeeds, need) {
			return fmt.Errorf("[exceptions]: %s: unknown need", need)
		}
	}
	required := Required(d)
	for _, need := range slices.Sorted(maps.Keys(d.Exceptions)) {
		if !slices.Contains(required, need) {
			return fmt.Errorf("stale exception: %s is not a required need", need)
		}
		if strings.TrimSpace(d.Exceptions[need]) == "" {
			return fmt.Errorf("[exceptions]: %s: a reason is required", need)
		}
	}
	return nil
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
