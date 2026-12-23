package gate

import "strings"

// headOf is the commit a gate judges: the one it is given, else that of HEAD, read once.
func (g *Gate) headOf(repo, head string) (string, error) {
	if head != "" {
		return head, nil
	}
	code, commit := g.git.Run(repo, "rev-parse", "--verify", "HEAD")
	if code != 0 {
		return "", failf("git rev-parse HEAD failed with exit %d in %s", code, repo)
	}
	return strings.TrimSpace(commit), nil
}

// committed reads a file of the commit, from dir: never what the disk holds in its place. found is false when the commit
// has no such file.
func (g *Gate) committed(dir, head, file string) (text string, found bool, err error) {
	code, listed := g.git.Run(dir, "ls-tree", "--name-only", head, "--", file)
	if code != 0 {
		return "", false, failf("git ls-tree %s -- %s failed with exit %d", head, file, code)
	}
	if listed == "" {
		return "", false, nil
	}
	code, text = g.git.Run(dir, "cat-file", "blob", head+":./"+file)
	if code != 0 {
		return "", false, failf("git cat-file %s:%s failed with exit %d", head, file, code)
	}
	return text, true, nil
}
