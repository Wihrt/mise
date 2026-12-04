package diagram

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// ErrNoSection is returned when a spec has no "## Diagramme" section.
var ErrNoSection = errors.New("spec has no \"## Diagramme\" section")

// LineError is returned for a Mermaid line outside the supported subset.
type LineError struct{ Line string }

func (e *LineError) Error() string { return "unsupported mermaid line: " + e.Line }

var (
	headerFlow   = regexp.MustCompile(`^(?:flowchart|graph) (?:TB|TD|BT|LR|RL)$`)
	headerClass  = regexp.MustCompile(`^classDiagram$`)
	nodeLine     = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)(?:\["([^"]*)"\])?$`)
	depLine      = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)(?:\["([^"]*)"\])? --> ([A-Za-z_][A-Za-z0-9_]*)(?:\["([^"]*)"\])?$`)
	classLine    = regexp.MustCompile(`^class ([A-Za-z_][A-Za-z0-9_]*)(?: \{)?$`)
	classDep     = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*) --> ([A-Za-z_][A-Za-z0-9_]*)$`)
	classInherit = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*) <\|-- ([A-Za-z_][A-Za-z0-9_]*)$`)
)

// ref is a node as written: an identifier and its optional label.
type ref struct{ id, label string }

type rawEdge struct {
	from, to ref
}

// ParseSpec reads the mermaid blocks of the "## Diagramme" section of a spec.
func ParseSpec(markdown string) (Diagram, error) {
	lines, ok := section(markdown)
	if !ok {
		return Diagram{}, ErrNoSection
	}
	d := New()
	labels := map[string]string{}
	var nodes []ref
	var edges []rawEdge
	view, inBlock, inBody := View(""), false, false
	first := false
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if !inBlock {
			if line == "```mermaid" {
				inBlock, first = true, true
			}
			continue
		}
		if line == "```" {
			inBlock = false
			continue
		}
		if line == "" {
			continue
		}
		switch {
		case first:
			first = false
			switch {
			case headerFlow.MatchString(line):
				view = Packages
			case headerClass.MatchString(line):
				view = Domain
			default:
				return Diagram{}, &LineError{Line: line}
			}
		case inBody:
			inBody = line != "}"
		default:
			if view == Packages {
				if m := nodeLine.FindStringSubmatch(line); m != nil {
					nodes = append(nodes, ref{m[1], m[2]})
				} else if m := depLine.FindStringSubmatch(line); m != nil {
					edges = append(edges, rawEdge{ref{m[1], m[2]}, ref{m[3], m[4]}})
				} else {
					return Diagram{}, &LineError{Line: line}
				}
				continue
			}
			if m := classLine.FindStringSubmatch(line); m != nil {
				d.AddNode(Domain, m[1])
				inBody = strings.HasSuffix(line, "{")
			} else if m := classDep.FindStringSubmatch(line); m != nil {
				d.AddEdge(Domain, Edge{From: m[1], To: m[2], Kind: Dep})
			} else if m := classInherit.FindStringSubmatch(line); m != nil {
				d.AddEdge(Domain, Edge{From: m[2], To: m[1], Kind: Inherit})
			} else {
				return Diagram{}, &LineError{Line: line}
			}
		}
	}
	all := append([]ref{}, nodes...)
	for _, e := range edges {
		all = append(all, e.from, e.to)
	}
	for _, r := range all {
		if r.label == "" {
			continue
		}
		if prev, seen := labels[r.id]; seen && prev != r.label {
			return Diagram{}, fmt.Errorf("node %s has two labels: %q and %q", r.id, prev, r.label)
		}
		labels[r.id] = r.label
	}
	key := func(r ref) string {
		if l, ok := labels[r.id]; ok {
			return l
		}
		return r.id
	}
	for _, n := range nodes {
		d.AddNode(Packages, key(n))
	}
	for _, e := range edges {
		d.AddEdge(Packages, Edge{From: key(e.from), To: key(e.to), Kind: Dep})
	}
	return d, nil
}

// section returns the lines between the "## Diagramme" heading and the next "## " heading.
func section(markdown string) ([]string, bool) {
	var out []string
	in, found := false, false
	for _, l := range strings.Split(markdown, "\n") {
		if strings.HasPrefix(l, "## ") {
			in = strings.TrimSpace(l) == "## Diagramme"
			found = found || in
			continue
		}
		if in {
			out = append(out, l)
		}
	}
	return out, found
}
