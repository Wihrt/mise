package domain

import (
	"strings"
	"testing"
)

func TestGitDiffAndLog(t *testing.T) {
	const fixed = "--no-ext-diff --no-textconv --no-color --ignore-submodules=none "
	if got := strings.Join(GitDiff("-U0", "a", "b"), " "); got != "diff --text "+fixed+"--src-prefix=a/ --dst-prefix=b/ -U0 a b" {
		t.Errorf("diff %q", got)
	}
	if got := strings.Join(GitLog("--name-only", "a..b"), " "); got != "log --no-show-signature "+fixed+"--name-only a..b" {
		t.Errorf("log %q", got)
	}
}
