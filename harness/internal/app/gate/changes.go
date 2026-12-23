package gate

import (
	"errors"
	"fmt"
	"path"
	"strings"

	apprules "github.com/Wihrt/mise/harness/internal/app/rules"
	"github.com/Wihrt/mise/harness/internal/domain/coverage"
	"github.com/Wihrt/mise/harness/internal/domain/rules"
)

// Range is what a gate on changed functions judges: what HEAD changes in a repository since a revision.
type Range struct {
	Repo, Base string
	// Head is the SHA of the commit judged; empty: that of HEAD.
	Head string
}

// goProduction tells the files whose functions are judged.
func goProduction(file string) bool { return path.Ext(file) == ".go" && !coverage.IsTestPath(file) }

// readChanged reads the production files HEAD changes since base: what list finds in them before and after, and the
// sources of HEAD by file.
func readChanged[F any](g *Gate, repo, base, head string, list func(file, src string) ([]F, error)) (before, after []F, sources map[string]string, err error) {
	reader := apprules.New(g.git)
	files, err := reader.Added(repo, base, head, goProduction)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("cannot read what %s...HEAD changes: %w", base, err)
	}
	deleted, err := reader.Deleted(repo, base, head, goProduction)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("cannot read what %s...HEAD deletes: %w", base, err)
	}
	sources = map[string]string{}
	// A function may have left a file that is gone.
	for _, f := range append(deleted, files...) {
		// A base that is not Go holds no function: everything is judged.
		old, _ := list(f.Path, f.Before)
		before = append(before, old...)
	}
	for _, f := range files {
		if f.After == "" {
			continue
		}
		if f.Link {
			return nil, nil, nil, fmt.Errorf("%s is a symbolic link: the gate cannot judge the code it leads to", rules.Escape(f.Path))
		}
		funcs, err := list(f.Path, f.After)
		if err != nil {
			return nil, nil, nil, errors.New(rules.Escape(err.Error()))
		}
		after = append(after, funcs...)
		sources[f.Path] = f.After
	}
	return before, after, sources, nil
}

// rootOf is the root of the repository.
func (g *Gate) rootOf(repo string) (string, error) {
	code, top := g.git.Run(repo, "rev-parse", "--show-toplevel")
	if code != 0 {
		return "", errors.New("git rev-parse --show-toplevel failed")
	}
	return strings.TrimSpace(top), nil
}
