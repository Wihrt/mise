package rules

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Wihrt/mise/harness/internal/domain/coverage"
	"github.com/Wihrt/mise/harness/internal/domain/criteria"
	"github.com/Wihrt/mise/harness/internal/domain/evidence"
	"github.com/Wihrt/mise/harness/internal/domain/rules"
)

// registry is the registry of the tests: acceptance commits list it, later commits keep editing it.
const registry = "TESTS.md"

// readTests reads the files the registry of the base names; no registry, no file.
func (c *comparison) readTests() error {
	text, err := c.optional(registry)
	if err != nil {
		return err
	}
	c.registry = criteria.ParseRegistry(text)
	var proofs []string
	for _, entry := range c.registry.Entries {
		proofs = append(proofs, entry.Proofs...)
	}
	c.tests = rules.NewTests(proofs)
	return nil
}

// exemptions names the added lines of the file that carry an exemption, numbered as in the head.
func (c *comparison) exemptions(status, file string) ([]rules.Change, error) {
	if status == "D" || !rules.Exemptible(file) {
		return nil, nil
	}
	diff, err := c.diff(c.base, file)
	if err != nil {
		return nil, err
	}
	var changes []rules.Change
	for _, block := range diff.Added {
		for i, line := range block.Lines {
			if marker, ok := rules.Exemption(file, line); ok {
				subject := fmt.Sprintf("%s:%d", file, block.Line+i)
				changes = append(changes, rules.Change{Kind: rules.ExemptionAdded, Subject: subject, Detail: marker})
			}
		}
	}
	return changes, nil
}

// test names a test the range deletes, or an accepted test or helper it rewrites.
func (c *comparison) test(status, file string) ([]rules.Change, error) {
	if status == "D" {
		return c.deletion(file), nil
	}
	// A file the base does not hold yet has nothing to keep.
	if status == "A" {
		return nil, nil
	}
	if emptied, err := c.emptied(status, file); err != nil || emptied {
		if err != nil {
			return nil, err
		}
		return c.report(rules.TestDeleted, file), nil
	}
	if !c.tests.Guard(file) {
		return nil, nil
	}
	keeps, err := c.judgement(file)
	if err != nil {
		return nil, err
	}
	rewritten, err := c.rewritten(c.base, file, keeps)
	if err != nil || !rewritten {
		return nil, err
	}
	return c.report(rules.TestTouched, file), nil
}

// deletion reports the deleted file when it was a test or the registry named it.
func (c *comparison) deletion(file string) []rules.Change {
	if !c.tests.Guard(file) && !coverage.IsTestPath(file) {
		return nil
	}
	return c.report(rules.TestDeleted, file)
}

// emptied tells whether a file of tests the head still holds has no test left.
func (c *comparison) emptied(status, file string) (bool, error) {
	if !rules.HoldsTests(file) {
		return false, nil
	}
	before, after, err := c.versions(status, file)
	return err == nil && rules.LosesItsTests(file, before, after), err
}

func (c *comparison) report(kind, file string) []rules.Change {
	c.reported[file] = true
	return []rules.Change{{Kind: kind, Subject: file}}
}

// unregistered names the proofs the head registry no longer names for their criterion, when the range changes it:
// repointed in one merge request, an accepted test would be free to rewrite in the next.
func (c *comparison) unregistered(list []string) ([]rules.Change, error) {
	i := slices.Index(list, registry)
	// The list alternates statuses and paths, and no status reads like the registry.
	if i == -1 {
		return nil, nil
	}
	_, after, err := c.versions(list[i-1], registry)
	if err != nil {
		return nil, err
	}
	var changes []rules.Change
	for _, proof := range criteria.Dropped(c.registry, criteria.ParseRegistry(after)) {
		if !c.reported[proof] {
			changes = append(changes, c.report(rules.TestTouched, proof)...)
		}
	}
	return changes, nil
}

// commit is a commit of the range.
type commit struct{ sha, subject, message string }

// history gives what the commits of the range say: the tests their acceptance commits brought and that the head
// rewrites, then the absences of criterion they declare.
func (c *comparison) history() ([]rules.Change, error) {
	// Git refuses a NUL in a message: it separates the fields and the commits.
	log, err := c.read("log", "-z", "--reverse", "--no-show-signature", "--format=%H%x00%s%x00%B", c.base+".."+c.head)
	if err != nil {
		return nil, err
	}
	var commits []commit
	for f := range slices.Chunk(nulList(log), 3) {
		commits = append(commits, commit{sha: f[0], subject: f[1], message: f[2]})
	}
	changes, err := c.accepted(commits)
	if err != nil {
		return nil, err
	}
	for _, one := range commits {
		for _, reason := range evidence.ParseWaiver(one.message) {
			changes = append(changes, rules.Change{Kind: rules.Waiver, Subject: one.sha[:7], Detail: reason})
		}
	}
	return changes, nil
}

// accepted compares to the head every file each acceptance commit of the range touches.
func (c *comparison) accepted(commits []commit) ([]rules.Change, error) {
	var changes []rules.Change
	var head map[string]bool
	for _, one := range commits {
		if !evidence.IsAcceptance(one.subject) {
			continue
		}
		if head == nil {
			var err error
			if head, err = c.tree(c.head); err != nil {
				return nil, err
			}
		}
		found, err := c.acceptedBy(one.sha, head)
		if err != nil {
			return nil, err
		}
		changes = append(changes, found...)
	}
	return changes, nil
}

// acceptedBy names the files of one acceptance commit that the head rewrites or no longer holds.
func (c *comparison) acceptedBy(sha string, head map[string]bool) ([]rules.Change, error) {
	// A merge commit shows what it brings to its first parent.
	list, err := c.read("log", "-1", "-z", "--root", "--no-show-signature", "--diff-merges=first-parent", "--no-renames",
		"--no-relative", "--ignore-submodules=none", "--name-only", "--format=", sha)
	if err != nil {
		return nil, err
	}
	then, err := c.tree(sha)
	if err != nil {
		return nil, err
	}
	var changes []rules.Change
	for _, file := range nulList(list) {
		// A file the commit deletes has no accepted content.
		if file == registry || c.reported[file] || !then[file] {
			continue
		}
		rewritten := !head[file]
		if !rewritten {
			if rewritten, err = c.rewritten(sha, file, rules.OnlyAddsTests); err != nil {
				return nil, err
			}
		}
		if rewritten {
			changes = append(changes, c.report(rules.TestTouched, file)...)
		}
	}
	return changes, nil
}

// nulList splits a list whose entries each end with a NUL.
func nulList(list string) []string {
	entries := strings.Split(list, "\x00")
	// What follows the last NUL is empty.
	return entries[:len(entries)-1]
}

// tree is the files of a commit.
func (c *comparison) tree(sha string) (map[string]bool, error) {
	list, err := c.read("ls-tree", "-r", "-z", "--full-tree", "--name-only", sha)
	if err != nil {
		return nil, err
	}
	files := map[string]bool{}
	for _, file := range nulList(list) {
		files[file] = true
	}
	return files, nil
}

// judgement is how a change to an accepted test, or to a helper of the accepted tests, is judged.
func (c *comparison) judgement(file string) (keeps, error) {
	if c.tests.Proof(file) || !rules.FreesItsTests(file) {
		return rules.OnlyAddsTests, nil
	}
	others, err := c.users(file)
	return func(file, before, after string, diff rules.Diff) bool {
		return rules.KeepsHelpers(file, before, after, diff, others)
	}, err
}

// users reads, at the merge base and at the head, the files that may use what the file declares.
func (c *comparison) users(file string) ([]rules.File, error) {
	var users []rules.File
	for _, commit := range []string{c.base, c.head} {
		files, err := c.tree(commit)
		if err != nil {
			return nil, err
		}
		for _, other := range slices.Sorted(maps.Keys(files)) {
			if !rules.MayUse(other, file) {
				continue
			}
			text, err := c.blob(commit, other)
			if err != nil {
				return nil, err
			}
			users = append(users, rules.File{Path: other, Text: text})
		}
	}
	return users, nil
}

// keeps tells whether a change to a file keeps what is guarded in it.
type keeps func(file, before, after string, diff rules.Diff) bool

// rewritten tells whether the head changes a file of the commit otherwise than by adding tests to it.
func (c *comparison) rewritten(from, file string, keeps keeps) (bool, error) {
	diff, err := c.diff(from, file)
	// No line changed: the same content.
	if err != nil || (!diff.Removed && len(diff.Added) == 0) {
		return false, err
	}
	before, err := c.blob(from, file)
	if err != nil {
		return false, err
	}
	after, err := c.blob(c.head, file)
	if err != nil {
		return false, err
	}
	return !keeps(file, before, after, diff), nil
}

// diff reads the lines the head changes to one file. No attribute nor configuration of the repository makes it
// binary, converts it or decorates it.
func (c *comparison) diff(from, file string) (rules.Diff, error) {
	// The adapter replaces what is not UTF-8: such a name matches no file, and its diff would be empty.
	if strings.ContainsRune(file, utf8.RuneError) {
		return rules.Diff{}, fmt.Errorf("the name of %s is not UTF-8", rules.Escape(file))
	}
	out, err := c.read("diff", "--text", "--no-ext-diff", "--no-textconv", "--no-color", "--no-renames", "--no-relative",
		"--inter-hunk-context=0", "-U0", from, c.head, "--", ":(top,literal)"+file)
	return rules.ParseDiff(out), err
}
