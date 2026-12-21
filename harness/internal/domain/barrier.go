package domain

import (
	"path"
	"strconv"
	"strings"
)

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
	TmpDir       string // opened for writing when not empty
	UID          int    // of the launcher: its session socket directory /run/user/<UID> is hidden when Docker is reachable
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
	expandAll := func(paths []string) []string {
		out := make([]string, len(paths))
		for i, p := range paths {
			out[i] = expand(p, f.Home)
		}
		return out
	}
	repo := []string{f.WorkRoot, f.GitCommonDir}
	write := append(expandAll(p.Write), repo...)
	if f.TmpDir != "" {
		write = append(write, f.TmpDir)
	}
	deny := []string{f.Home}
	if p.Docker {
		// allowAllUnixSockets lets the SSH agent's socket through with Docker's: the directory that holds it is hidden.
		deny = append(deny, "/run/user/"+strconv.Itoa(f.UID))
	}
	return Settings{
		AllowedDomains:      p.Hosts,
		DenyRead:            deny,
		AllowRead:           append(expandAll(p.Read), repo...),
		AllowWrite:          write,
		AllowAllUnixSockets: p.Docker,
	}
}

// miseDirs are the mise directories of the home that a policy never opens for writing.
var miseDirs = []string{"~/.local/share/mise", "~/.config/mise", "~/.local/state/mise"}

// Weaknesses lists the rules that weaken the barrier, one line per offending value: the home opened as a whole
// for reading or writing, a mise directory (or a parent or a child of one) opened for writing, no host, the host "*".
func (p Policy) Weaknesses(home string) []string {
	var out []string
	if len(p.Hosts) == 0 {
		out = append(out, "network.hosts is empty")
	}
	for _, h := range p.Hosts {
		if h == "*" {
			out = append(out, `network.hosts opens every host: "*"`)
		}
	}
	for _, entry := range p.Read {
		if expand(entry, home) == home {
			out = append(out, "filesystem.read opens the home: "+entry)
		}
	}
	for _, entry := range p.Write {
		full := expand(entry, home)
		if full == home {
			out = append(out, "filesystem.write opens the home: "+entry)
			continue
		}
		for _, m := range miseDirs {
			m = expand(m, home)
			if full == m || strings.HasPrefix(full, m+"/") || strings.HasPrefix(m, full+"/") {
				out = append(out, "filesystem.write opens a mise directory: "+entry)
				break
			}
		}
	}
	return out
}

// expand makes a path of the policy absolute and clean: "~" and "~/x" are the home's.
func expand(p, home string) string {
	if p == "~" {
		return path.Clean(home)
	}
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		return path.Join(home, rest)
	}
	return path.Clean(p)
}

// ReopenAround splits every read path that holds a write path strictly inside it, and no write path at or above it,
// into the entries that lead to nothing writable: srt binds a re-opened read path read-only after the write binds,
// which would hide the writable path inside it. children lists the names inside a directory; the entries on the
// way to a write path are split again, and the write path itself stays listed. A read path that is a write
// path, or lies in one, is kept whole.
func ReopenAround(read, write []string, children func(dir string) []string) []string {
	var out []string
	for _, r := range read {
		out = append(out, split(r, write, children)...)
	}
	return out
}

func split(dir string, write []string, children func(string) []string) []string {
	holds := false
	for _, w := range write {
		if dir == w || strings.HasPrefix(dir, w+"/") {
			return []string{dir}
		}
		holds = holds || strings.HasPrefix(w, dir+"/")
	}
	if !holds {
		return []string{dir}
	}
	var out []string
	for _, c := range children(dir) {
		out = append(out, split(dir+"/"+c, write, children)...)
	}
	return out
}

// maskNames are the files and directories srt 0.0.84 protects in the launch directory (DANGEROUS_FILES and
// DANGEROUS_DIRECTORIES of its sandbox-utils.js, less ".git"): one that does not exist is bound to /dev/null for the
// command, and git then lists it as untracked.
var maskNames = []string{
	".bash_profile", ".bashrc", ".gitconfig", ".gitmodules", ".idea", ".mcp.json",
	".profile", ".ripgreprc", ".vscode", ".zprofile", ".zshrc",
}

// MaskExcludes lists the git ignore patterns, anchored at the repository root, of the masks srt makes in the
// launch directory prefix (relative to the root, "" or ending in "/"): the names for which present is false.
func MaskExcludes(prefix string, present func(name string) bool) []string {
	var out []string
	for _, n := range maskNames {
		if !present(n) {
			out = append(out, "/"+prefix+n)
		}
	}
	return out
}
