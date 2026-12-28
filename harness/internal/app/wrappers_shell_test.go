package app

import (
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain"
)

func TestShellGuardSeesThroughTheWrappers(t *testing.T) {
	for _, c := range wrapped("bash -c ls") {
		want := domain.Deny
		if c == "bash -c ls" || c == "\\bash -c ls" {
			want = domain.Ask // called directly: its string is the parser's to read
		}
		check(t, NewShellGuard(fieldsParser{}), bash(c), want)
	}
	for _, c := range []string{"/bin/bash -c ls", "$SHELL -c ls", "${SHELL} -c ls"} {
		check(t, NewShellGuard(fieldsParser{}), bash(c), domain.Ask)
	}
	check(t, NewShellGuard(fieldsParser{}), bash("nohup bash script.sh"), domain.Allow)
}
