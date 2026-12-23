// Package rules lists the changes to the rules between two revisions. It reads git objects and runs nothing of the
// repository.
package rules

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/Wihrt/mise/harness/internal/app/revision"
	"github.com/Wihrt/mise/harness/internal/domain"
	"github.com/Wihrt/mise/harness/internal/domain/criteria"
	"github.com/Wihrt/mise/harness/internal/domain/rules"
)

// Git runs git in a directory: its exit code and its standard output.
type Git interface {
	Run(dir string, args ...string) (code int, stdout string)
}

// Service compares two revisions.
type Service struct{ git Git }

// New builds the service.
func New(git Git) *Service { return &Service{git: git} }

// comparison is one run: the two commits and what the base declares.
type comparison struct {
	git        Git
	repo       string
	base, head string
	// extra are the patterns of [rules] files of the stack.toml of the base.
	extra []string
	// tests are those the TESTS.md of the base names by `Implemented by`, with their helpers.
	tests rules.Tests
	// registry is that of the base.
	registry criteria.Registry
	// reported are the tests already named: one line each.
	reported map[string]bool
}

// Changes lists what needs an approval, or is shown, in what head changes since its common ancestor with base: rules,
// exemptions, accepted and deleted tests, declared absences of criterion. A git command that fails, or a declaration of
// the base that cannot be read, is an error: never an empty list.
func (s *Service) Changes(repo, base, head string) ([]rules.Change, error) {
	c := &comparison{git: s.git, repo: repo, reported: map[string]bool{}}
	if err := c.resolve(base, head); err != nil {
		return nil, err
	}
	if err := c.readExtra(); err != nil {
		return nil, err
	}
	if err := c.readTests(); err != nil {
		return nil, err
	}
	list, err := c.changed("--name-status")
	if err != nil {
		return nil, err
	}
	var changes []rules.Change
	for entry := range slices.Chunk(list, 2) {
		found, err := c.entry(entry[0], entry[1])
		if err != nil {
			return nil, err
		}
		changes = append(changes, found...)
	}
	dropped, err := c.unregistered(list)
	if err != nil {
		return nil, err
	}
	changes = append(changes, dropped...)
	history, err := c.history()
	if err != nil {
		return nil, err
	}
	return append(changes, history...), nil
}

// AddedFile is a file a range changes: its two versions, empty where it does not exist, and the lines added to it.
type AddedFile struct {
	Path          string
	Before, After string
	Lines         []string
	// Link tells that the head holds a symbolic link: its content is a path, the code is elsewhere.
	Link bool
}

// Added gives, for each file keep accepts, what head changes since its common ancestor with base: the diff of the two
// commits, so what a merge commit brings counts, and a renamed file is added whole. A git command that fails is an
// error, never an empty list.
func (s *Service) Added(repo, base, head string, keep func(file string) bool) ([]AddedFile, error) {
	// A submodule, mode 160000, is no file, and a deleted file, mode 000000, adds nothing.
	added := func(meta []string) bool { return meta[1] != "160000" && meta[4] != "D" }
	return s.entries(repo, base, head, keep, added, (*comparison).addedTo)
}

// Deleted gives, for each file keep accepts that head no longer holds, its text at the common ancestor: what the range
// takes away, and may have moved elsewhere. After and Lines are empty.
func (s *Service) Deleted(repo, base, head string, keep func(file string) bool) ([]AddedFile, error) {
	// The head holds no file, or a submodule, where the base held one.
	deleted := func(meta []string) bool {
		return (meta[1] == "000000" || meta[1] == "160000") && meta[0] != ":160000"
	}
	return s.entries(repo, base, head, keep, deleted, (*comparison).removedFrom)
}

// entries reads, with read, the files keep accepts whose entry of the raw list is wanted. An entry is
// `:<mode> <mode> <object> <object> <status>`.
func (s *Service) entries(repo, base, head string, keep func(string) bool, wanted func(meta []string) bool,
	read func(c *comparison, meta []string, file string) (AddedFile, error),
) ([]AddedFile, error) {
	c := &comparison{git: s.git, repo: repo}
	if err := c.resolve(base, head); err != nil {
		return nil, err
	}
	list, err := c.changed("--raw")
	if err != nil {
		return nil, err
	}
	var files []AddedFile
	for entry := range slices.Chunk(list, 2) {
		meta := strings.Fields(entry[0])
		if !wanted(meta) || !keep(entry[1]) {
			continue
		}
		one, err := read(c, meta, entry[1])
		if err != nil {
			return nil, err
		}
		files = append(files, one)
	}
	return files, nil
}

// removedFrom reads what a file held before it went.
func (c *comparison) removedFrom(_ []string, file string) (AddedFile, error) {
	before, err := c.blob(c.base, file)
	return AddedFile{Path: file, Before: before}, err
}

// addedTo reads what an entry of the raw list adds to its file.
func (c *comparison) addedTo(meta []string, file string) (AddedFile, error) {
	one := AddedFile{Path: file, Link: meta[1] == "120000"}
	diff, err := c.diff(c.base, file)
	if err != nil {
		return one, err
	}
	for _, block := range diff.Added {
		one.Lines = append(one.Lines, block.Lines...)
	}
	status := meta[4]
	// A file that takes the place of a submodule has no earlier content.
	if meta[0] == ":160000" {
		status = "A"
	}
	one.Before, one.After, err = c.versions(status, file)
	return one, err
}

// changed lists the files that differ between the base and the head, in the format of the flag. The configuration of
// the clone can neither make the paths relative nor hide a submodule.
func (c *comparison) changed(format string) ([]string, error) {
	list, err := c.read(domain.GitDiff("--no-renames", "--no-relative", format, "-z", c.base, c.head)...)
	if err != nil {
		return nil, err
	}
	return nulList(list), nil
}

// resolve sets the head commit and, as base, its merge base with the base revision.
func (c *comparison) resolve(base, head string) error {
	var commits []string
	for _, rev := range []string{base, head} {
		commit, err := revision.Commit(c.git, c.repo, rev)
		if err != nil {
			return err
		}
		commits = append(commits, commit)
	}
	ancestor, err := c.read("merge-base", commits[0], commits[1])
	if err != nil {
		return fmt.Errorf("%s and %s have no common ancestor: %w", base, head, err)
	}
	c.base, c.head = strings.TrimSpace(ancestor), commits[1]
	return nil
}

// readExtra reads [rules] files of the stack.toml at the root of the base; no file, no pattern.
func (c *comparison) readExtra() error {
	data, err := c.optional("stack.toml")
	if err != nil {
		return err
	}
	var stack struct {
		Rules struct {
			Files []string `toml:"files"`
		} `toml:"rules"`
	}
	if err := toml.Unmarshal([]byte(data), &stack); err != nil {
		return fmt.Errorf("stack.toml of the base: %w", err)
	}
	for _, pattern := range stack.Rules.Files {
		if _, err := path.Match(pattern, ""); err != nil {
			return fmt.Errorf("stack.toml of the base: [rules] files: %q: %w", pattern, err)
		}
	}
	c.extra = stack.Rules.Files
	return nil
}

// optional reads a file at the root of the base, empty when the base has none.
func (c *comparison) optional(file string) (string, error) {
	found, err := c.read("ls-tree", "--full-tree", "--name-only", c.base, file)
	if err != nil || found == "" {
		return "", err
	}
	return c.blob(c.base, file)
}

// entry gives the lines one entry of the name-status list leads to: the rule, the exemptions and the test.
func (c *comparison) entry(status, file string) ([]rules.Change, error) {
	var changes []rules.Change
	for _, judge := range []func(status, file string) ([]rules.Change, error){c.judge, c.exemptions, c.test} {
		found, err := judge(status, file)
		if err != nil {
			return nil, err
		}
		changes = append(changes, found...)
	}
	return changes, nil
}

// judge gives the changes to the rules one line of the name-status list carries.
func (c *comparison) judge(status, file string) ([]rules.Change, error) {
	// Only a mise configuration modified in place and not named by the repository is judged by its content.
	if status == "M" && rules.IsMiseConfig(file) && !rules.Matches(c.extra, file) {
		return c.judgeMise(file)
	}
	if rules.IsControlFile(file, c.extra) {
		return []rules.Change{{Kind: rules.ControlFile, Subject: file}}, nil
	}
	if path.Base(file) == "pyproject.toml" {
		return c.judgePyproject(status, file)
	}
	return nil, nil
}

// judgeMise compares the two versions of a mise configuration.
func (c *comparison) judgeMise(file string) ([]rules.Change, error) {
	before, after, err := c.versions("M", file)
	if err != nil {
		return nil, err
	}
	return rules.CompareMise(toml.Unmarshal, file, before, after), nil
}

// judgePyproject compares the [tool] table of the two versions of a pyproject.toml.
func (c *comparison) judgePyproject(status, file string) ([]rules.Change, error) {
	before, after, err := c.versions(status, file)
	if err != nil || !rules.ToolTableChanged(toml.Unmarshal, before, after) {
		return nil, err
	}
	return []rules.Change{{Kind: rules.ControlFile, Subject: file}}, nil
}

// versions reads a file at the base and at the head, empty on the side where the status says it does not exist.
func (c *comparison) versions(status, file string) (before, after string, err error) {
	if status != "A" {
		if before, err = c.blob(c.base, file); err != nil {
			return "", "", err
		}
	}
	if status != "D" {
		after, err = c.blob(c.head, file)
	}
	return before, after, err
}

// blob reads a git object as it is stored: no filter nor textconv of the repository.
func (c *comparison) blob(commit, file string) (string, error) {
	return c.read("cat-file", "blob", commit+":"+file)
}

// read runs git and gives its output; any exit code but 0 is an error.
func (c *comparison) read(args ...string) (string, error) {
	code, out := c.git.Run(c.repo, args...)
	if code != 0 {
		return "", fmt.Errorf("git %s failed with exit %d", strings.Join(args, " "), code)
	}
	return out, nil
}
