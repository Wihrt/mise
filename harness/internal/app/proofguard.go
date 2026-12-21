package app

import (
	"slices"
	"strings"

	"github.com/Wihrt/mise/harness/internal/domain"
)

// ProofGuard keeps the check proof for `harness check run`: no session writes it.
type ProofGuard struct {
	parser CommandParser
}

// NewProofGuard builds the policy.
func NewProofGuard(parser CommandParser) *ProofGuard { return &ProofGuard{parser: parser} }

const (
	proofFile    = ".tdd/check-proof.json"
	proofRefusal = "The check proof (.tdd/check-proof.json) is written by `harness check run` only: run it instead of writing it."
)

// Evaluate implements Policy.
func (p *ProofGuard) Evaluate(req domain.Request) domain.Decision {
	if req.EditsFile() && isProof(req.Path) || !req.EditsFile() && p.writesProof(req) {
		return domain.Denied(proofRefusal)
	}
	return domain.Allowed()
}

// isProof reports the path of the check proof.
func isProof(path string) bool { return strings.HasSuffix(path, proofFile) }

// writesProof reports a command that redirects into the proof or has tee, cp, mv or rm change it.
func (p *ProofGuard) writesProof(req domain.Request) bool {
	for _, inv := range p.parser.Parse(req.Command) {
		if slices.ContainsFunc(inv.Writes, isProof) {
			return true
		}
		args := inv.Args()
		if len(args) == 0 {
			continue
		}
		if inv.Name() == "cp" {
			args = args[len(args)-1:] // only the destination is written
		}
		if slices.Contains([]string{"tee", "cp", "mv", "rm"}, inv.Name()) && slices.ContainsFunc(args, isProof) {
			return true
		}
	}
	return false
}
