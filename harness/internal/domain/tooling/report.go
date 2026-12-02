package tooling

// Kind is how a requirement stands.
type Kind string

// The kinds of line.
const (
	OK       Kind = "OK"
	Missing  Kind = "MISSING"
	Accepted Kind = "ACCEPTED"
)

// Line is one requirement of the report.
type Line struct {
	Kind        Kind
	Requirement string
	Detail      string
}

// String is the report line: OK carries no detail.
func (l Line) String() string {
	if l.Kind == OK || l.Detail == "" {
		return string(l.Kind) + " " + l.Requirement
	}
	return string(l.Kind) + " " + l.Requirement + ": " + l.Detail
}

// Verdict passes when no line is MISSING.
func Verdict(lines []Line) bool {
	for _, l := range lines {
		if l.Kind == Missing {
			return false
		}
	}
	return true
}

// InFolder prefixes the requirement of every line with the folder it was judged in.
func InFolder(dir string, lines []Line) []Line {
	out := make([]Line, len(lines))
	for i, l := range lines {
		l.Requirement = dir + "/" + l.Requirement
		out[i] = l
	}
	return out
}
