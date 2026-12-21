// Package factory holds the rules of the verdicts of the factory workflow.
package factory

import (
	"path"
	"regexp"
	"strings"
)

var datePrefix = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}-`)

// Branch is the name the run is published under: factory/<name>, the name being the file of the spec
// without its folder, its leading date and its -design.md ending.
func Branch(spec string) string {
	name := strings.TrimSuffix(path.Base(spec), ".md")
	name = datePrefix.ReplaceAllString(name, "")
	return "factory/" + strings.TrimSuffix(name, "-design")
}

// Review is why the review wrote something, or "" when it wrote nothing: the tree of HEAD is the one
// recorded before the review and git reports no modified or untracked file.
func Review(headTree, wantTree, status string) string {
	if headTree != wantTree {
		return "the tree of HEAD changed"
	}
	if status != "" {
		return "the working tree is not clean"
	}
	return ""
}
