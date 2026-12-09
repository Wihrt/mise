package main

import (
	"fmt"
	"io"

	"github.com/Wihrt/mise/harness/internal/adapters/claudecode"
	"github.com/Wihrt/mise/harness/internal/adapters/git"
	"github.com/Wihrt/mise/harness/internal/adapters/manifests"
	"github.com/Wihrt/mise/harness/internal/adapters/mise"
	"github.com/Wihrt/mise/harness/internal/adapters/prek"
	"github.com/Wihrt/mise/harness/internal/adapters/repofiles"
	"github.com/Wihrt/mise/harness/internal/adapters/stacktoml"
	"github.com/Wihrt/mise/harness/internal/app"
	"github.com/Wihrt/mise/harness/internal/app/tooling"
)

// newAudit builds the tooling audit; its report goes to out.
func newAudit(out io.Writer) *tooling.Audit {
	return newAuditOver(mise.NewReader(), out)
}

func newAuditOver(reader *mise.Reader, out io.Writer) *tooling.Audit {
	return tooling.New(stacktoml.New(), repofiles.New(), reader, prek.New(), manifests.New(), out)
}

// snapshotAuditor audits the snapshot of a repository with a mise that trusts it if it trusts the repository.
type snapshotAuditor struct{}

func (snapshotAuditor) Audit(root, dir string) (bool, []string, error) {
	return tooling.NewAuditor(newAuditOver(mise.NewReader().ForSnapshot(root, dir), nil)).Audit(dir)
}

// toolingStatus runs the SessionStart hook: the audit of the repository of the
// session, or nothing outside a repository. It never refuses.
func toolingStatus(stdin io.Reader, stdout, stderr io.Writer) int {
	cwd, err := claudecode.ReadCwd(stdin)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "harness: %v\n", err)
		return 0
	}
	app.NewToolingStatus(git.NewRepo(), newAudit(nil), stdout).Run(cwd)
	return 0
}
