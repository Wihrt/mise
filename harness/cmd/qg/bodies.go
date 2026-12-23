package main

import (
	"context"
	"io"

	"github.com/Wihrt/mise/harness/internal/adapters/fsys"
	"github.com/Wihrt/mise/harness/internal/adapters/git"
	"github.com/Wihrt/mise/harness/internal/adapters/gotool"
	"github.com/Wihrt/mise/harness/internal/adapters/mise"
	"github.com/Wihrt/mise/harness/internal/app/gate"
	"github.com/Wihrt/mise/harness/internal/app/quality"
)

// parseBodies reads the command line of `qg gate bodies`.
func parseBodies(args []string) (gate.BodiesOptions, error) {
	return parseRange("qg gate bodies", args)
}

// judgeBodies plays the bodies gate: its lines, and whether it refuses nothing.
func judgeBodies(ctx context.Context, o gate.BodiesOptions) ([]string, bool, error) {
	return gate.New(git.NewRunner(), fsys.New(), mise.NewRunner(), io.Discard).Bodies(o, gotool.New(ctx))
}

// bodiesControl is the bodies gate as a control of `qg run`.
func bodiesControl(ctx context.Context, o gate.BodiesOptions) quality.Control {
	return judgementControl(ctx, "bodies", judgeBodies, o)
}
