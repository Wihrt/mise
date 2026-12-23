package git

import (
	"os"
	"strconv"
)

// settings are those a repository cannot choose for a gate: a commit graph gives a commit other parents, a file system
// monitor says a changed file did not change, and a hook runs
// in the worktree a gate checks out.
var settings = [][2]string{{"core.commitGraph", "false"}, {"core.fsmonitor", "false"}, {"core.hooksPath", "/dev/null"}}

// Env is the environment of the git a gate runs: history and objects are read as the commits store them, whatever was
// written under .git after they were frozen.
func Env() []string {
	env := append(os.Environ(), "GIT_NO_REPLACE_OBJECTS=1", "GIT_GRAFT_FILE=/dev/null")
	// The configuration the caller gives by the environment is kept.
	n, _ := strconv.Atoi(os.Getenv("GIT_CONFIG_COUNT"))
	for _, s := range settings {
		at := strconv.Itoa(n)
		env = append(env, "GIT_CONFIG_KEY_"+at+"="+s[0], "GIT_CONFIG_VALUE_"+at+"="+s[1])
		n++
	}
	return append(env, "GIT_CONFIG_COUNT="+strconv.Itoa(n))
}
