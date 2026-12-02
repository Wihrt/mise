package app

import (
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain"
)

func TestShellGuardSeesThroughTheWrappers(t *testing.T) {
	for _, c := range wrapped("bash -c ls") {
		check(t, NewShellGuard(fieldsParser{}), bash(c), domain.Deny)
	}
	check(t, NewShellGuard(fieldsParser{}), bash("/bin/bash -c ls"), domain.Deny)
	check(t, NewShellGuard(fieldsParser{}), bash("$SHELL -c ls"), domain.Deny)
	check(t, NewShellGuard(fieldsParser{}), bash("${SHELL} -c ls"), domain.Deny)
	check(t, NewShellGuard(fieldsParser{}), bash("\\bash -c ls"), domain.Deny)
	check(t, NewShellGuard(fieldsParser{}), bash("nohup bash script.sh"), domain.Allow)
}
