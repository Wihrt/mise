package criteria

import (
	"fmt"
	"slices"
	"strings"
)

// RegistryFile is the path of the registry.
const RegistryFile = "TESTS.md"

// Input is what the rules judge.
type Input struct {
	Registry    *Registry // nil: no TESTS.md
	Definitions []Definition
	Citations   []Citation             // of every tracked file read, Markdown included
	Files       map[string]bool        // tracked files present in the tree
	Dirs        map[string]bool        // folders holding a tracked file
	Named       map[string]map[ID]bool // IDs each tracked plan read names
}

// Violation is a rule broken, with where to fix it and the files it involves.
type Violation struct {
	File     string
	Line     int
	ID       ID
	Reason   string
	Involved []string
}

func (v Violation) String() string {
	return fmt.Sprintf("%s:%d: %s: %s", v.File, v.Line, v.ID, v.Reason)
}

// Check applies the rules of the registry, sorted by file then line.
func Check(in Input) []Violation {
	var vs []Violation
	var entries []Entry
	if in.Registry != nil {
		entries = in.Registry.Entries
	}
	entry, replaced, prefixes := map[ID]bool{}, map[ID]bool{}, map[string]bool{}
	for _, e := range entries {
		entry[e.ID] = true
		prefixes[e.ID.Prefix()] = true
		for _, r := range e.Replaces {
			replaced[r] = true
		}
	}

	for _, d := range in.Definitions {
		if entry[d.ID] || replaced[d.ID] {
			continue
		}
		reason := "not in " + RegistryFile
		if in.Registry == nil {
			reason = "no " + RegistryFile
		}
		vs = append(vs, Violation{d.File, d.Line, d.ID, reason, []string{d.File, RegistryFile}})
	}

	cited := map[string]map[ID]bool{}
	for _, c := range in.Citations {
		if cited[c.File] == nil {
			cited[c.File] = map[ID]bool{}
		}
		cited[c.File][c.ID] = true
	}
	seen := map[ID]bool{}
	for _, e := range entries {
		at := func(reason string, involved ...string) Violation {
			return Violation{RegistryFile, e.Line, e.ID, reason, involved}
		}
		if seen[e.ID] {
			vs = append(vs, at("defined twice", RegistryFile))
		}
		seen[e.ID] = true
		if len(e.Proofs) == 0 && len(e.Plans) == 0 {
			vs = append(vs, at("no Implemented by", RegistryFile))
		}
		if len(e.Proofs) > 0 && len(e.Plans) > 0 {
			vs = append(vs, at("both implemented and planned", RegistryFile))
		}
		for _, p := range e.Plans {
			switch {
			case !IsPlan(p) || !in.Files[p]:
				vs = append(vs, at(p+": not a tracked plan", RegistryFile, p))
			case !in.Named[p][e.ID]:
				vs = append(vs, at(fmt.Sprintf("%s: does not name %s", p, e.ID), RegistryFile, p))
			}
		}
		for _, r := range e.Replaces {
			if entry[r] {
				vs = append(vs, Violation{RegistryFile, e.Line, r, "both an entry and replaced", []string{RegistryFile}})
			}
		}
		for _, p := range e.Proofs {
			switch {
			case in.Dirs[p]:
				vs = append(vs, at(p+": not a file", RegistryFile, p))
			case !in.Files[p]:
				vs = append(vs, at(p+": not a tracked file", RegistryFile, p))
			case !cited[p][e.ID]:
				vs = append(vs, at(fmt.Sprintf("%s: does not cite [%s]", p, e.ID), RegistryFile, p))
			}
		}
	}

	for _, c := range in.Citations {
		if !strings.HasSuffix(c.File, ".md") && prefixes[c.ID.Prefix()] && !entry[c.ID] {
			vs = append(vs, Violation{c.File, c.Line, c.ID, "cited but not in " + RegistryFile, []string{c.File, RegistryFile}})
		}
	}

	slices.SortStableFunc(vs, func(a, b Violation) int {
		if c := strings.Compare(a.File, b.File); c != 0 {
			return c
		}
		return a.Line - b.Line
	})
	return vs
}

// Select keeps the violations that involve a changed file.
func Select(vs []Violation, changed []string) []Violation {
	var kept []Violation
	for _, v := range vs {
		if slices.ContainsFunc(v.Involved, func(f string) bool { return slices.Contains(changed, f) }) {
			kept = append(kept, v)
		}
	}
	return kept
}
