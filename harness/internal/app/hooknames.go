package app

// HookNames lists the hooks `harness hook` runs: those the harness command builds, and tooling-status.
var HookNames = []string{
	"require-worktree", "never-merge", "git-bypass-guard", "guard-subagent-model", "search-hint",
	"agent-guard", "tooling-guard", "shell-guard", "config-guard", "cluster-guard", "tooling-status", "agent-env",
}
