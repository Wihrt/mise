package domain

import (
	"encoding/json"
	"slices"
	"strings"
)

var (
	deniedEnvVars   = []string{"GITHUB_TOKEN", "GITLAB_TOKEN", "OAUTH_TOKEN", "VAULT_TOKEN", "RTK_ANTHROPIC_API_KEY"}
	deniedFiles     = []string{"~/.config/gh", "~/.config/glab-cli", "~/.kube",
		"~/.config/fnox", "~/.ssh", "~/.aws", "~/.netrc", "~/.docker/config.json", "~/.claude/.credentials.json"}
	miseUserDirs = []string{"~/.local/share/mise", "~/.local/state/mise"}
	// miseWritable are the folders of the mise user dirs the tasks may write.
	miseWritable = []string{"~/.local/state/mise/task-sources", "~/.local/state/mise/task-history", "~/.local/state/mise/task-auto-outputs"}
	// agentCaches are the folders the user's tools read outside the sandbox: the agent has its own under ~/.cache/agent.
	agentCaches = []string{"~/.cache/prek", "~/.cache/go-build", "~/go/pkg/mod", "~/.cache/uv"}
	agentEnvVars    = []string{"GH_TOKEN", "GITLAB_ACCESS_TOKEN"}
	sandboxRequired = []struct {
		key  string
		want bool
	}{
		{"enabled", true},
		{"failIfUnavailable", true},
		{"allowUnsandboxedCommands", false},
	}
)

// SandboxProblems checks the sandbox block of a settings.json: the sandbox is on and cannot be
// bypassed, the strong credentials are denied to the shell and the agent tokens are left to it.
// The texts are sorted, none when the block conforms.
func SandboxProblems(settings []byte) []string {
	var config struct {
		Sandbox *struct {
			Enabled                  *bool `json:"enabled"`
			FailIfUnavailable        *bool `json:"failIfUnavailable"`
			AllowUnsandboxedCommands *bool `json:"allowUnsandboxedCommands"`
			Credentials              struct {
				EnvVars []struct{ Name, Mode string } `json:"envVars"`
				Files   []struct{ Path, Mode string } `json:"files"`
			} `json:"credentials"`
			Filesystem struct {
				AllowWrite []string `json:"allowWrite"`
			} `json:"filesystem"`
		} `json:"sandbox"`
		Hooks struct {
			SessionStart []hookGroup
		} `json:"hooks"`
	}
	if err := json.Unmarshal(settings, &config); err != nil {
		return []string{"sandbox: " + err.Error()}
	}
	s := config.Sandbox
	if s == nil {
		return []string{"sandbox: missing"}
	}
	var out []string
	flags := []*bool{s.Enabled, s.FailIfUnavailable, s.AllowUnsandboxedCommands}
	for i, r := range sandboxRequired {
		if flags[i] == nil || *flags[i] != r.want {
			out = append(out, "sandbox."+r.key+": want "+map[bool]string{true: "true", false: "false"}[r.want])
		}
	}
	var envDenied, envPresent, filesDenied []string
	for _, e := range s.Credentials.EnvVars {
		envPresent = append(envPresent, e.Name)
		if e.Mode == "deny" {
			envDenied = append(envDenied, e.Name)
		}
	}
	for _, f := range s.Credentials.Files {
		if f.Mode == "deny" {
			filesDenied = append(filesDenied, f.Path)
		}
	}
	for _, n := range deniedEnvVars {
		if !slices.Contains(envDenied, n) {
			out = append(out, "sandbox.credentials.envVars: "+n+" not denied")
		}
	}
	for _, p := range deniedFiles {
		if !slices.Contains(filesDenied, p) {
			out = append(out, "sandbox.credentials.files: "+p+" not denied")
		}
	}
	for _, n := range agentEnvVars {
		if slices.Contains(envPresent, n) {
			out = append(out, "sandbox.credentials.envVars: "+n+" must stay")
		}
	}
	for _, p := range s.Filesystem.AllowWrite {
		p = homeRelative(p)
		if coversMiseTools(p) {
			out = append(out, "sandbox.filesystem.allowWrite: "+p+" must not be writable")
		}
	}
	if !hasSessionHook(config.Hooks.SessionStart, "harness hook agent-env") {
		out = append(out, "hooks.SessionStart: lacks the command hook harness hook agent-env")
	}
	slices.Sort(out)
	return out
}

// hookGroup is a group of hooks of settings.json.
type hookGroup struct {
	Hooks []struct{ Type, Command string }
}

// hasSessionHook says whether a group holds a command hook whose command ends with suffix.
func hasSessionHook(groups []hookGroup, suffix string) bool {
	for _, g := range groups {
		for _, h := range g.Hooks {
			if h.Type == "command" && strings.HasSuffix(h.Command, suffix) {
				return true
			}
		}
	}
	return false
}

// homeRelative writes a path under the home folder with a leading ~, without a trailing slash.
func homeRelative(p string) string {
	p = strings.Replace(p, "$HOME", "~", 1)
	if p != "/" {
		p = strings.TrimSuffix(p, "/")
	}
	if rest, ok := strings.CutPrefix(p, "/home/"); ok {
		_, after, _ := strings.Cut(rest, "/")
		if after == "" {
			return "~"
		}
		return "~/" + after
	}
	return p
}

// within says whether path is dir or sits under it, by whole segments.
func within(path, dir string) bool { return path == dir || strings.HasPrefix(path, dir+"/") }

// coversMiseTools says whether a writable path is a user mise folder, sits under one or contains one
// (so does / and /home, which hold the home folder),
// bar the folders the tasks write.
func coversMiseTools(p string) bool {
	if slices.ContainsFunc(miseWritable, func(d string) bool { return within(p, d) }) {
		return false
	}
	if p == "/" || p == "/home" {
		return true
	}
	return slices.ContainsFunc(append(slices.Clone(miseUserDirs), agentCaches...), func(d string) bool { return within(p, d) || within(d, p) })
}
