// Package factory decides the verdicts of the factory workflow from the state the run keeps in the
// git configuration of the clone.
package factory

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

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
	// ReadStateOrEmpty is the content of the private file name of the git directory, "" when it is absent.
	ReadStateOrEmpty(dir, name string) (string, error)
	// Commits lists the commits of base..HEAD, oldest first.
	Commits(dir, base string) ([]factory.Commit, error)
}

// Service gives the verdicts.
type Service struct {
	repo Repo
	plan *appplan.Service
}

// New builds the service.
func New(repo Repo, plan *appplan.Service) *Service { return &Service{repo: repo, plan: plan} }

const (
	plansDir      = "docs/superpowers/plans"
	feedbackFile  = "factory-feedback"
	rejectionFile = "factory-rejections"
)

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
	if err := s.repo.WriteState(dir, "factory-current", slug+"\n"); err != nil {
		return "", false, err
	}
	return slug, true, s.repo.WriteState(dir, feedbackFile, "")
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

// Stack is one slice per task of the plan, the first one based on the target branch of the run.
func (s *Service) Stack(dir string) ([]factory.Slice, error) {
	base, err := s.config(dir, "factory.base")
	if err != nil {
		return nil, err
	}
	target, err := s.config(dir, "factory.target")
	if err != nil {
		return nil, err
	}
	branch, err := s.Branch(dir)
	if err != nil {
		return nil, err
	}
	file, err := s.planFile(dir, base)
	if err != nil {
		return nil, err
	}
	p, err := s.plan.Read(filepath.Join(dir, file))
	if err != nil {
		return nil, err
	}
	commits, err := s.repo.Commits(dir, base)
	if err != nil {
		return nil, err
	}
	slugs := make([]string, 0, len(p.Tasks))
	for _, t := range p.Tasks {
		slugs = append(slugs, t.Slug)
	}
	return factory.Stack(slugs, commits, branch, target)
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

// TaskBase is the commit before the first acceptance commit of the current task.
func (s *Service) TaskBase(dir string) (string, error) {
	slug, err := s.repo.ReadState(dir, "factory-current")
	if err != nil {
		return "", err
	}
	base, err := s.config(dir, "factory.base")
	if err != nil {
		return "", err
	}
	commits, err := s.repo.Commits(dir, base)
	if err != nil {
		return "", err
	}
	parent, ok := factory.TaskBase(commits, slug)
	if !ok {
		return "", fmt.Errorf("no acceptance commit of %s since %s", slug, base)
	}
	return parent, nil
}

// ReviewVerdict reads the answer of the task review. Approved, the stored instruction is cleared; refused,
// the answer becomes the instruction and n is the number of refusals of the current task.
func (s *Service) ReviewVerdict(dir, answer string) (approved bool, n int, err error) {
	if strings.TrimSpace(answer) == "" {
		return false, 0, errors.New("the review gave no answer")
	}
	slug, err := s.repo.ReadState(dir, "factory-current")
	if err != nil {
		return false, 0, err
	}
	if factory.Approved(answer) {
		return true, 0, s.repo.WriteState(dir, feedbackFile, "")
	}
	n, err = s.rejections(dir, slug)
	if err != nil {
		return false, 0, err
	}
	n++
	if err := s.repo.WriteState(dir, rejectionFile, factory.Record(slug, n)); err != nil {
		return false, 0, err
	}
	return false, n, s.repo.WriteState(dir, feedbackFile, answer)
}

func (s *Service) rejections(dir, slug string) (int, error) {
	record, err := s.repo.ReadStateOrEmpty(dir, rejectionFile)
	return factory.Rejections(record, slug), err
}

// ReviewBudget is the number of refusals the current task may still get, and false when it has none left.
func (s *Service) ReviewBudget(dir string) (int, bool, error) {
	slug, err := s.repo.ReadState(dir, "factory-current")
	if err != nil {
		return 0, false, err
	}
	n, err := s.rejections(dir, slug)
	if err != nil {
		return 0, false, err
	}
	return factory.MaxRejections - n, n < factory.MaxRejections, nil
}

// Feedback is the instruction kept for the agents, "" when there is none.
func (s *Service) Feedback(dir string) (string, error) {
	return s.repo.ReadStateOrEmpty(dir, feedbackFile)
}

// Instruct keeps the text of a gate as the instruction for the agents when it starts with the letter, and
// reports whether it did.
func (s *Service) Instruct(dir, letter, text string) (bool, error) {
	instruction, ok := factory.Instruction(letter, text)
	if !ok {
		return false, nil
	}
	return true, s.repo.WriteState(dir, feedbackFile, instruction)
}
