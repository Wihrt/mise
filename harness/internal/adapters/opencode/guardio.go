// Package opencode speaks the guard protocol of the OpenCode agent: a tool call as JSON on stdin, a decision as
// JSON on stdout.
package opencode

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/Wihrt/mise/harness/internal/domain"
)

type call struct {
	Tool  string `json:"tool"`
	Cwd   string `json:"cwd"`
	Input struct {
		Command   string `json:"command"`
		Workdir   string `json:"workdir"`
		Path      string `json:"path"`
		PatchText string `json:"patchText"`
	} `json:"input"`
}

// patchMarkers are the patch lines that name a touched file; OpenCode reads them with surrounding spaces trimmed.
var patchMarkers = []string{"*** Add File: ", "*** Update File: ", "*** Delete File: "}

// moveMarker names the new path of a moved file; OpenCode trims only the end of that line.
const moveMarker = "*** Move to: "

// Read decodes an OpenCode tool call into the requests the guards judge: one per touched file for a patch, one
// for any other known call, none for a call the guards do not look at.
func Read(r io.Reader) ([]domain.Request, error) {
	var c call
	if err := json.NewDecoder(r).Decode(&c); err != nil {
		return nil, fmt.Errorf("decode guard input: %w", err)
	}
	in := c.Input
	switch c.Tool {
	case "shell":
		if in.Command == "" {
			return nil, nil
		}
		cwd := c.Cwd
		if in.Workdir != "" {
			cwd = resolve(c.Cwd, in.Workdir)
		}
		return []domain.Request{{Tool: "Bash", Command: in.Command, Cwd: cwd}}, nil
	case "write", "edit":
		if in.Path == "" {
			return nil, nil
		}
		tool := "Write"
		if c.Tool == "edit" {
			tool = "Edit"
		}
		return []domain.Request{{Tool: tool, Path: resolve(c.Cwd, in.Path), Cwd: c.Cwd}}, nil
	case "patch":
		var reqs []domain.Request
		for _, line := range strings.Split(in.PatchText, "\n") {
			for _, m := range patchMarkers {
				if path, ok := strings.CutPrefix(strings.TrimSpace(line), m); ok {
					reqs = append(reqs, domain.Request{Tool: "Edit", Path: resolve(c.Cwd, strings.TrimSpace(path)), Cwd: c.Cwd})
				}
			}
			if path, ok := strings.CutPrefix(strings.TrimRight(line, " \t\r"), moveMarker); ok {
				reqs = append(reqs, domain.Request{Tool: "Edit", Path: resolve(c.Cwd, strings.TrimSpace(path)), Cwd: c.Cwd})
			}
		}
		return reqs, nil
	}
	return nil, nil
}

func resolve(cwd, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(cwd, path)
}

type output struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason,omitempty"`
}

// Write encodes a decision; a hint counts as allow.
func Write(w io.Writer, d domain.Decision) error {
	out := output{Decision: "allow"}
	switch d.Verdict {
	case domain.Deny:
		out = output{Decision: "deny", Reason: d.Reason}
	case domain.Ask:
		out = output{Decision: "ask", Reason: d.Reason}
	}
	if err := json.NewEncoder(w).Encode(out); err != nil {
		return fmt.Errorf("encode guard decision: %w", err)
	}
	return nil
}
