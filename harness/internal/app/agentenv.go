package app

import "strings"

// Appender adds text to the end of a file.
type Appender interface {
	Append(path, content string) error
}

// AgentEnv gives the shell of the agent its variables at the start of a session.
type AgentEnv struct{ files Appender }

// NewAgentEnv builds the use case.
func NewAgentEnv(files Appender) *AgentEnv { return &AgentEnv{files: files} }

// agentEnv lists the variables and their value under the home folder.
var agentEnv = [][2]string{
	{"MISE_DATA_DIR", "/.local/share/mise-agent"},
	{"MISE_CACHE_DIR", "/.cache/mise-agent"},
	{"MISE_SHARED_INSTALL_DIRS", "/.local/share/mise/installs"},
	{"MISE_IGNORED_CONFIG_PATHS", "/.config/mise/config.local.toml"},
	{"PREK_HOME", "/.cache/agent/prek"},
	{"GOMODCACHE", "/.cache/agent/go-mod"},
	{"GOCACHE", "/.cache/agent/go-build"},
	{"UV_CACHE_DIR", "/.cache/agent/uv"},
}

// Run appends one `export NAME='value'` line per variable to envFile, the file Claude Code
// sources before each Bash command. Without envFile it writes nothing. It never refuses.
func (a *AgentEnv) Run(home, envFile string) {
	if envFile == "" {
		return
	}
	var b strings.Builder
	for _, v := range agentEnv {
		b.WriteString("export " + v[0] + "='" + home + v[1] + "'\n")
	}
	_ = a.files.Append(envFile, b.String())
}
