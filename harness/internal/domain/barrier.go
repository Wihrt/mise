package domain

import "strings"

// Policy is what the barrier lets an agent reach, as declared by the user.
type Policy struct {
	Hosts  []string
	Read   []string
	Write  []string
	Docker bool
}

// Facts are the things of the machine and of the work repository the settings depend on.
type Facts struct {
	Home         string
	WorkRoot     string
	GitCommonDir string
}

// Settings are the sandbox settings computed from a policy and the facts.
type Settings struct {
	AllowedDomains      []string
	DenyRead            []string
	AllowRead           []string
	AllowWrite          []string
	AllowAllUnixSockets bool
}

// Compute opens the work repository and its common git dir for writing, denies the home for reading and
// re-opens what the policy and the work repository need inside it. A "~/" path of the policy is the home's.
func Compute(p Policy, f Facts) Settings {
	expand := func(paths []string) []string {
		out := make([]string, len(paths))
		for i, path := range paths {
			out[i] = path
			if rest, ok := strings.CutPrefix(path, "~/"); ok {
				out[i] = f.Home + "/" + rest
			}
		}
		return out
	}
	repo := []string{f.WorkRoot, f.GitCommonDir}
	return Settings{
		AllowedDomains:      p.Hosts,
		DenyRead:            []string{f.Home},
		AllowRead:           append(expand(p.Read), repo...),
		AllowWrite:          append(expand(p.Write), repo...),
		AllowAllUnixSockets: p.Docker,
	}
}

// miseDirs are the mise directories of the home that a policy never opens for writing.
var miseDirs = []string{"~/.local/share/mise", "~/.config/mise", "~/.local/state/mise"}

// Weaknesses lists the rules that weaken the barrier, one line per offending value: the home opened as a whole
// for reading or writing, a mise directory (or a parent or a child of one) opened for writing, no host, the host "*".
func (p Policy) Weaknesses(home string) []string {
	expand := func(path string) string {
		if path == "~" {
			return home
		}
		if rest, ok := strings.CutPrefix(path, "~/"); ok {
			return home + "/" + rest
		}
		return path
	}
	var out []string
	if len(p.Hosts) == 0 {
		out = append(out, "network.hosts is empty")
	}
	for _, h := range p.Hosts {
		if h == "*" {
			out = append(out, `network.hosts opens every host: "*"`)
		}
	}
	for _, path := range p.Read {
		if expand(path) == home {
			out = append(out, "filesystem.read opens the home: "+path)
		}
	}
	for _, path := range p.Write {
		full := expand(path)
		if full == home {
			out = append(out, "filesystem.write opens the home: "+path)
			continue
		}
		for _, m := range miseDirs {
			m = expand(m)
			if full == m || strings.HasPrefix(full, m+"/") || strings.HasPrefix(m, full+"/") {
				out = append(out, "filesystem.write opens a mise directory: "+path)
				break
			}
		}
	}
	return out
}
