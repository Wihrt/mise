package domain

import "slices"

// What a test can write under .git, and what a repository commits, changes what `git diff` prints: an attribute that
// calls Go binary, a textconv, an external diff, other prefixes. Every diff a gate reads, its content or its list of
// files, is asked with these.
var diffAsStored = []string{"--no-ext-diff", "--no-textconv", "--no-color", "--ignore-submodules=none"}

// GitDiff is the command line of `git diff`; args say what is compared, and how renames and paths are read.
func GitDiff(args ...string) []string {
	return slices.Concat([]string{"diff", "--text"}, diffAsStored, []string{"--src-prefix=a/", "--dst-prefix=b/"}, args)
}

// GitLog is the command line of a `git log` whose list of files a gate reads.
func GitLog(args ...string) []string {
	return slices.Concat([]string{"log", "--no-show-signature"}, diffAsStored, args)
}
