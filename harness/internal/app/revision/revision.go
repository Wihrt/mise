// Package revision reads what a command line or a gate names in git: the one commit of a revision, and the files of a
// commit. It runs nothing of the repository.
package revision

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Git runs git in a directory and returns its exit code and standard output.
type Git interface {
	Run(dir string, args ...string) (code int, stdout string)
}

// expansions are the refs git may take a name for, in the order it tries them.
var expansions = []string{"%s", "refs/%s", "refs/tags/%s", "refs/heads/%s", "refs/remotes/%s", "refs/remotes/%s/HEAD"}

// Commit is the SHA of the commit a revision names, in the repository of dir. A name git may take for more than one ref
// is refused with its candidates: whoever pushes a ref must not choose what is judged. A full SHA and a full ref name
// are what they say.
func Commit(git Git, dir, rev string) (string, error) {
	if err := unambiguous(git, dir, rev); err != nil {
		return "", err
	}
	code, commit := git.Run(dir, "rev-parse", "--verify", "--quiet", "--end-of-options", rev+"^{commit}")
	if code != 0 {
		return "", fmt.Errorf("%s is not a commit git knows: git rev-parse --verify --quiet --end-of-options %s^{commit} failed with exit %d", rev, rev, code)
	}
	return strings.TrimSpace(commit), nil
}

// name is the ref name a revision starts from: what precedes the first suffix.
func name(rev string) string {
	for _, suffix := range []string{"~", "^", ":", "@{"} {
		rev, _, _ = strings.Cut(rev, suffix)
	}
	return rev
}

// isFullSHA tells an object name: git reads it as one whatever ref is called like it.
func isFullSHA(rev string) bool {
	return (len(rev) == 40 || len(rev) == 64) && strings.Trim(rev, "0123456789abcdef") == ""
}

func unambiguous(git Git, dir, rev string) error {
	stem := name(rev)
	if stem == "" || isFullSHA(stem) {
		return nil
	}
	found, err := refsNamed(git, dir, stem)
	if err != nil {
		return err
	}
	if found, err = abbreviated(git, dir, stem, found); err != nil {
		return err
	}
	full := strings.HasPrefix(stem, "refs/")
	switch {
	case full && slices.Contains(found, stem):
		return nil
	case len(found) > 1:
		return fmt.Errorf("%s is ambiguous: %s (name the one you mean in full)", rev, strings.Join(found, ", "))
	case full && len(found) == 1:
		return errors.New("there is no ref " + stem + ": git would read " + found[0])
	}
	return nil
}

// refsNamed are the refs git may take the name for.
func refsNamed(git Git, dir, stem string) ([]string, error) {
	var found []string
	for _, expansion := range expansions {
		ref := fmt.Sprintf(expansion, stem)
		// show-ref says 1 for a ref that is not there.
		switch code, _ := git.Run(dir, "show-ref", "--verify", "--quiet", ref); code {
		case 0:
			found = append(found, ref)
		case 1:
		default:
			return nil, fmt.Errorf("git show-ref --verify --quiet %s failed with exit %d", ref, code)
		}
	}
	return found, nil
}

// abbreviated adds to the refs of a name the commits whose SHA it begins: git takes the ref, and a reader takes the
// commit.
func abbreviated(git Git, dir, stem string, refs []string) ([]string, error) {
	// git reads no SHA in fewer than four characters.
	if len(refs) == 0 || len(stem) < 4 || strings.Trim(stem, "0123456789abcdefABCDEF") != "" {
		return refs, nil
	}
	code, objects := git.Run(dir, "rev-parse", "--disambiguate="+stem)
	if code != 0 {
		return nil, fmt.Errorf("git rev-parse --disambiguate=%s failed with exit %d", stem, code)
	}
	for _, object := range strings.Fields(objects) {
		if _, kind := git.Run(dir, "cat-file", "-t", object); strings.TrimSpace(kind) == "commit" {
			refs = append(refs, "commit "+object)
		}
	}
	return refs, nil
}
