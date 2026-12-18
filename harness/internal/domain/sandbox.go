package domain

import (
	"encoding/json"
	"slices"
	"strings"
)

var (
	deniedEnvVars   = []string{"GITHUB_TOKEN", "GITLAB_TOKEN", "OAUTH_TOKEN", "VAULT_TOKEN"}
	deniedFiles     = []string{"~/.config/gh", "~/.config/glab-cli", "~/.kube"}
	miseUserDirs    = []string{"~/.local/share/mise", "~/.local/state/mise"}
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
		p = strings.TrimSuffix(strings.Replace(p, "$HOME", "~", 1), "/")
		if slices.Contains(miseUserDirs, p) {
			out = append(out, "sandbox.filesystem.allowWrite: "+p+" must not be writable")
		}
	}
	slices.Sort(out)
	return out
}
