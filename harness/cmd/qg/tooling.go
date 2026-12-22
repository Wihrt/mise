package main

import (
	"io"

	"github.com/Wihrt/mise/harness/internal/adapters/manifests"
	"github.com/Wihrt/mise/harness/internal/adapters/mise"
	"github.com/Wihrt/mise/harness/internal/adapters/prek"
	"github.com/Wihrt/mise/harness/internal/adapters/repofiles"
	"github.com/Wihrt/mise/harness/internal/adapters/stacktoml"
	"github.com/Wihrt/mise/harness/internal/app/tooling"
)

// newAudit builds the tooling audit; its report goes to out.
func newAudit(out io.Writer) *tooling.Audit {
	return tooling.New(stacktoml.New(), repofiles.New(), mise.NewReader(), prek.New(), manifests.New(), out)
}
