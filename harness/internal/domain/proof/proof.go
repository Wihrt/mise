// Package proof is the proof that `mise run check` passed on a commit, and the verdict on it.
package proof

import (
	"encoding/json"
	"fmt"
	"time"
)

// Proof is what `harness check run` recorded about one run of the check task.
type Proof struct {
	SHA          string    `json:"sha"`
	CleanBefore  bool      `json:"clean_before"`
	CleanAfter   bool      `json:"clean_after"`
	ExitCode     int       `json:"exit_code"`
	StartedAt    time.Time `json:"started_at"`
	FinishedAt   time.Time `json:"finished_at"`
	LastLine     string    `json:"last_line"`
	MutationBase string    `json:"mutation_base"`
}

// Verdict lists the reasons a proof does not hold; none means it holds.
type Verdict struct{ Reasons []string }

// Pass reports a proof that holds.
func (v Verdict) Pass() bool { return len(v.Reasons) == 0 }

// Parse reads a proof from its JSON.
func Parse(data string) (Proof, error) {
	var p Proof
	err := json.Unmarshal([]byte(data), &p)
	return p, err
}

// Encode writes a proof as JSON.
func Encode(p Proof) string {
	data, _ := json.MarshalIndent(p, "", "  ") // a struct of plain fields always encodes
	return string(data) + "\n"
}

// Short is the abbreviated form of a commit SHA.
func Short(sha string) string {
	if len(sha) < 7 {
		return sha
	}
	return sha[:7]
}

// Judge says whether the proof holds for the commit head and a tree that is clean or not.
// An empty wantBase leaves the mutation base unjudged.
func Judge(p Proof, head string, clean bool, wantBase string) Verdict {
	var reasons []string
	if p.SHA != head {
		reasons = append(reasons, fmt.Sprintf("STALE proof for %s, HEAD is %s", Short(p.SHA), Short(head)))
	}
	if !p.CleanBefore || !p.CleanAfter || !clean {
		reasons = append(reasons, "DIRTY")
	}
	if p.ExitCode != 0 {
		reasons = append(reasons, fmt.Sprintf("CHECK FAILED exit=%d", p.ExitCode))
	}
	if wantBase != "" && p.MutationBase != wantBase {
		reasons = append(reasons, fmt.Sprintf("BASE %s, want %s", p.MutationBase, wantBase))
	}
	return Verdict{Reasons: reasons}
}
