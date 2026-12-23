package main

import (
	"github.com/Wihrt/mise/harness/internal/adapters/git"
	"github.com/Wihrt/mise/harness/internal/app/revision"
)

// resolve replaces each revision a command line names by the SHA of its one commit, and leaves the empty ones: every
// subcommand reads a base or a head here.
func resolve(repo string, revisions ...*string) error {
	for _, r := range revisions {
		if *r == "" {
			continue
		}
		sha, err := revision.Commit(git.NewRunner(), repo, *r)
		if err != nil {
			return err
		}
		*r = sha
	}
	return nil
}

// resolvedChanges lists what changed since the one commit a base names.
type resolvedChanges struct{ changes *git.Repo }

func (r resolvedChanges) ChangedFiles(dir, base string) ([]string, error) {
	if err := resolve(dir, &base); err != nil {
		return nil, err
	}
	return r.changes.ChangedFiles(dir, base)
}
