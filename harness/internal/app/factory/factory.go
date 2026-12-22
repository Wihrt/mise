// Package factory decides the verdicts of the factory workflow from the state the run keeps in the
// git configuration of the clone.
package factory

import (
	"fmt"
	"path/filepath"

	appplan "github.com/Wihrt/mise/harness/internal/app/plan"
	"github.com/Wihrt/mise/harness/internal/domain/factory"
)

// Repo reads and writes the clone the run works in.
type Repo interface {
	// Config is the value of a git configuration key, and false when it is not set.
	Config(dir, key string) (string, bool)
	// AddedFiles lists the files under prefix added between base and HEAD.
	AddedFiles(dir, base, prefix string) ([]string, error)
	// HeadTree is the tree of HEAD.
	HeadTree(dir string) (string, error)
	// Status is the porcelain status of the working tree, untracked files included.
	Status(dir string) (string, error)
	// LastSubject is the subject of the last commit.
	LastSubject(dir string) (string, error)
	// ReadState is the content of the private file name of the git directory.
	ReadState(dir, name string) (string, error)
	// WriteState stores content in the private file name of the git directory.
	WriteState(dir, name, content string) error
}

// Service gives the verdicts.
type Service struct {
	repo Repo
	plan *appplan.Service
}

// New builds the service.
func New(repo Repo, plan *appplan.Service) *Service { return &Service{repo: repo, plan: plan} }

const plansDir = "docs/superpowers/plans"

func (s *Service) config(dir, key string) (string, error) {
	v, ok := s.repo.Config(dir, key)
	if !ok {
		return "", fmt.Errorf("git config %s is not set", key)
	}
	return v, nil
}

// planFile is the only plan the run added since its base.
func (s *Service) planFile(dir, base string) (string, error) {
	added, err := s.repo.AddedFiles(dir, base, plansDir)
	if err != nil {
		return "", err
	}
	if len(added) != 1 {
		return "", fmt.Errorf("want one plan added under %s since %s, found %d", plansDir, base, len(added))
	}
	return added[0], nil
}

// next is the first task not delivered, and the plan file it comes from.
func (s *Service) next(dir string) (slug, file string, ok bool, err error) {
	base, err := s.config(dir, "factory.base")
	if err != nil {
		return "", "", false, err
	}
	file, err = s.planFile(dir, base)
	if err != nil {
		return "", "", false, err
	}
	task, ok, err := s.plan.Next(dir, filepath.Join(dir, file), base)
	return task.Slug, file, ok, err
}

// PlanReady is the plan file of the run, and an error when it does not read.
func (s *Service) PlanReady(dir string) (string, error) {
	_, file, _, err := s.next(dir)
	return file, err
}

// Next is the first task not delivered, kept in the file factory-current of the git directory; false
// when none is left.
func (s *Service) Next(dir string) (string, bool, error) {
	slug, _, ok, err := s.next(dir)
	if err != nil || !ok {
		return "", false, err
	}
	return slug, true, s.repo.WriteState(dir, "factory-current", slug+"\n")
}

// Remaining is the first task not delivered, and false when all are.
func (s *Service) Remaining(dir string) (string, bool, error) {
	slug, _, ok, err := s.next(dir)
	return slug, ok, err
}

// ReviewWrote is why the review wrote something, or "" when it did not.
func (s *Service) ReviewWrote(dir string) (string, error) {
	want, err := s.config(dir, "factory.tree")
	if err != nil {
		return "", err
	}
	head, err := s.repo.HeadTree(dir)
	if err != nil {
		return "", err
	}
	status, err := s.repo.Status(dir)
	if err != nil {
		return "", err
	}
	return factory.Review(head, want, status), nil
}

// Branch is the name the run is published under.
func (s *Service) Branch(dir string) (string, error) {
	spec, err := s.config(dir, "factory.spec")
	if err != nil {
		return "", err
	}
	return factory.Branch(spec), nil
}

// NotDelivered is why the current task is not delivered, or "" when it is.
func (s *Service) NotDelivered(dir string) (string, error) {
	slug, err := s.repo.ReadState(dir, "factory-current")
	if err != nil {
		return "", err
	}
	subject, err := s.repo.LastSubject(dir)
	if err != nil {
		return "", err
	}
	status, err := s.repo.Status(dir)
	if err != nil {
		return "", err
	}
	return factory.Delivered(status, subject, slug), nil
}
