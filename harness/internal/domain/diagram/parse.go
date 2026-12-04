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
	classLine    = regexp.MustCompile(`^class ([A-Za-z_][A-Za-z0-9_]*)(?:\["([^"]*)"\])?(?: \{)?$`)
	classDep     = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*) --> ([A-Za-z_][A-Za-z0-9_]*)$`)
	classInherit = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*) <\|-- ([A-Za-z_][A-Za-z0-9_]*)$`)
)

// ref is a node as written: an identifier and its optional label.
type ref struct{ id, label string }

type rawEdge struct {
	from, to ref
	kind     EdgeKind
}

// ParseSpec reads the mermaid blocks of the "## Diagramme" section of a spec.
func ParseSpec(markdown string) (Diagram, error) {
	lines, ok := section(markdown)
	if !ok {
		return Diagram{}, ErrNoSection
	}
	d := New()
	nodes := map[View][]ref{}
	edges := map[View][]rawEdge{}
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
		if line == "" || strings.HasPrefix(line, "%%") {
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
					nodes[Packages] = append(nodes[Packages], ref{m[1], m[2]})
				} else if m := depLine.FindStringSubmatch(line); m != nil {
					edges[Packages] = append(edges[Packages], rawEdge{ref{m[1], m[2]}, ref{m[3], m[4]}, Dep})
				} else {
					return Diagram{}, &LineError{Line: line}
				}
				continue
			}
			if m := classLine.FindStringSubmatch(line); m != nil {
				nodes[Domain] = append(nodes[Domain], ref{m[1], m[2]})
				inBody = strings.HasSuffix(line, "{")
			} else if m := classDep.FindStringSubmatch(line); m != nil {
				edges[Domain] = append(edges[Domain], rawEdge{ref{m[1], ""}, ref{m[2], ""}, Dep})
			} else if m := classInherit.FindStringSubmatch(line); m != nil {
				edges[Domain] = append(edges[Domain], rawEdge{ref{m[2], ""}, ref{m[1], ""}, Inherit})
			} else {
				return Diagram{}, &LineError{Line: line}
			}
		}
	}
	for _, v := range []View{Packages, Domain} {
		if err := resolve(&d, v, nodes[v], edges[v]); err != nil {
			return Diagram{}, err
		}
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

// resolve adds the nodes and edges of one view, keyed by label when there is one.
func resolve(d *Diagram, v View, nodes []ref, edges []rawEdge) error {
	all := append([]ref{}, nodes...)
	for _, e := range edges {
		all = append(all, e.from, e.to)
	}
	labels := map[string]string{}
	for _, r := range all {
		if r.label == "" {
			continue
		}
		if prev, seen := labels[r.id]; seen && prev != r.label {
			return fmt.Errorf("node %s has two labels: %q and %q", r.id, prev, r.label)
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
		d.AddNode(v, key(n))
	}
	for _, e := range edges {
		d.AddEdge(v, Edge{From: key(e.from), To: key(e.to), Kind: e.kind})
	}
	return nil
}
