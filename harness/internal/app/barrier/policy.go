// Package barrier computes the sandbox settings of an agent from the declared policy and the work repository.
package barrier

import (
	"errors"
	"io"

	"github.com/Wihrt/mise/harness/internal/domain"
)

// ErrNotARepository is returned outside a git work tree.
var ErrNotARepository = errors.New("not inside a git repository")

// Policies reads the declared policy.
type Policies interface {
	Read(path string) (domain.Policy, error)
}

// Repo locates the work repository of a directory.
type Repo interface {
	Toplevel(dir string) (string, bool)
	CommonDir(dir string) (string, bool)
}

// Encoder writes settings in the format of the sandbox runtime.
type Encoder func(w io.Writer, s domain.Settings) error

// Policy is the `barrier policy` use case.
type Policy struct {
	policies Policies
	repo     Repo
	encode   Encoder
	home     string
	session  string
}

// NewPolicy builds the use case for a user whose home is home.
func NewPolicy(policies Policies, repo Repo, encode Encoder, home, session string) *Policy {
	return &Policy{policies: policies, repo: repo, encode: encode, home: home, session: session}
}

// Run writes to w the settings for dir: the policy at path, the root and the common git dir of dir's repository.
func (p *Policy) Run(dir, path string, w io.Writer) error {
	root, ok := p.repo.Toplevel(dir)
	if !ok {
		return ErrNotARepository
	}
	common, ok := p.repo.CommonDir(dir)
	if !ok {
		return ErrNotARepository
	}
	policy, err := p.policies.Read(path)
	if err != nil {
		return err
	}
	return p.encode(w, domain.Compute(policy, domain.Facts{Home: p.home, WorkRoot: root, GitCommonDir: common, SessionDir: p.session}))
}
