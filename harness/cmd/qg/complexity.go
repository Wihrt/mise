package main

import (
	"context"
	"io"

	"github.com/Wihrt/mise/harness/internal/adapters/complexity"
	"github.com/Wihrt/mise/harness/internal/adapters/fsys"
	"github.com/Wihrt/mise/harness/internal/adapters/git"
	"github.com/Wihrt/mise/harness/internal/adapters/mise"
	"github.com/Wihrt/mise/harness/internal/app/gate"
	"github.com/Wihrt/mise/harness/internal/app/quality"
)

// judgeComplexity plays the complexity gate: its lines, and whether it refuses nothing.
func judgeComplexity(_ context.Context, o gate.Range) ([]string, bool, error) {
	return gate.New(git.NewRunner(), fsys.New(), mise.NewRunner(), io.Discard).Complexity(o, complexity.Measures)
}

// complexityControl is the complexity gate as a control of `qg run`.
func complexityControl(ctx context.Context, o gate.Range) quality.Control {
	return judgementControl(ctx, "complexity", judgeComplexity, o)
}
