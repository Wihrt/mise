// Package plan names the first task of a plan that no commit delivers yet.
package plan

import (
	"fmt"

	"github.com/Wihrt/mise/harness/internal/domain/plan"
)

// Reader reads a file.
type Reader interface{ Read(string) (string, error) }

// Log lists the subjects of the commits of base..HEAD.
type Log interface {
	Subjects(dir, base string) ([]string, error)
}

// Service reads a plan and the log of a repository.
type Service struct {
	reader Reader
	log    Log
}

// New builds the service.
func New(r Reader, l Log) *Service { return &Service{reader: r, log: l} }

// Next is the first task of the plan not delivered since base, and false when none is left.
func (s *Service) Next(repo, planPath, base string) (plan.Task, bool, error) {
	p, err := s.Read(planPath)
	if err != nil {
		return plan.Task{}, false, err
	}
	subjects, err := s.log.Subjects(repo, base)
	if err != nil {
		return plan.Task{}, false, err
	}
	task, ok := p.Next(subjects)
	return task, ok, nil
}

// Read is the plan of the file.
func (s *Service) Read(planPath string) (plan.Plan, error) {
	data, err := s.reader.Read(planPath)
	if err != nil {
		return plan.Plan{}, fmt.Errorf("read plan: %w", err)
	}
	return plan.Parse(data)
}
