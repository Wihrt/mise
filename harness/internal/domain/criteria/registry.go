package criteria

import (
	"path"
	"regexp"
	"strings"
)

// Entry is an entry of the registry.
type Entry struct {
	ID       ID
	Line     int
	Proofs   []string
	Plans    []string
	Replaces []ID
}

// Registry is the content of TESTS.md.
type Registry struct{ Entries []Entry }

var (
	entryRe    = regexp.MustCompile(`^\*\*([A-Z][A-Z0-9]*-[0-9]+[a-z]?)\s.*\*\*$`)
	backtickRe = regexp.MustCompile("`([^`]*)`")
)

const (
	implementedBy = "- Implemented by:"
	plannedBy     = "- Planned by:"
	replaces      = "- Replaces:"
)

// Planned counts the entries that carry at least one plan.
func (r Registry) Planned() int {
	n := 0
	for _, e := range r.Entries {
		if len(e.Plans) > 0 {
			n++
		}
	}
	return n
}

// ParseRegistry reads the entries of a registry: a line "**<ID> <title>**" up to the next entry or the next
// Markdown heading. Fenced code blocks are not read.
func ParseRegistry(text string) Registry {
	var reg Registry
	inFence := false
	open := false
	for i, line := range splitLines(text) {
		if fence(line) {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if m := entryRe.FindStringSubmatch(line); m != nil {
			reg.Entries = append(reg.Entries, Entry{ID: ID(m[1]), Line: i + 1})
			open = true
			continue
		}
		if strings.HasPrefix(line, "#") {
			open = false
		}
		if !open {
			continue
		}
		e := &reg.Entries[len(reg.Entries)-1]
		if rest, ok := strings.CutPrefix(line, implementedBy); ok {
			e.Proofs = append(e.Proofs, paths(rest)...)
		}
		if rest, ok := strings.CutPrefix(line, plannedBy); ok {
			e.Plans = append(e.Plans, paths(rest)...)
		}
		if rest, ok := strings.CutPrefix(line, replaces); ok {
			for _, id := range idRe.FindAllString(rest, -1) {
				e.Replaces = append(e.Replaces, ID(id))
			}
		}
	}
	return reg
}

// normalize cleans a path of an "Implemented by" line: "./a/b.go." becomes "a/b.go".
func normalize(p string) string {
	p = strings.TrimSuffix(strings.TrimSpace(p), ".")
	if p == "" {
		return ""
	}
	return path.Clean(p)
}

// paths lists the normalized paths between backticks of a line.
func paths(rest string) []string {
	var out []string
	for _, m := range backtickRe.FindAllStringSubmatch(rest, -1) {
		if p := normalize(m[1]); p != "" {
			out = append(out, p)
		}
	}
	return out
}
