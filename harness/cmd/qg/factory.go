package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Wihrt/mise/harness/internal/adapters/fsys"
	"github.com/Wihrt/mise/harness/internal/adapters/git"
	appfactory "github.com/Wihrt/mise/harness/internal/app/factory"
	appplan "github.com/Wihrt/mise/harness/internal/app/plan"
)

// factoryStdin is where the review's answer is read from.
var factoryStdin io.Reader = os.Stdin

// runFactory implements `qg factory <plan-ready|next|done|review-clean|delivered|task-base|review-verdict|review-budget|feedback|instruct|branch|stack> [--repo <dir>] [--for <letter>]`: each verb
// prints its verdict on stdout and exits 0, 1 or 2 (ERROR <message>).
func runFactory(args []string, stdout, stderr io.Writer) int {
	var letter string
	verdicts := map[string]func(*appfactory.Service, string) (string, int, error){
		"plan-ready": func(s *appfactory.Service, dir string) (string, int, error) {
			file, err := s.PlanReady(dir)
			return "READY " + file, 0, err
		},
		"next": func(s *appfactory.Service, dir string) (string, int, error) {
			slug, ok, err := s.Next(dir)
			if !ok {
				return "DONE", 1, err
			}
			return "NEXT " + slug, 0, err
		},
		"done": func(s *appfactory.Service, dir string) (string, int, error) {
			slug, ok, err := s.Remaining(dir)
			if ok {
				return "REMAINING " + slug, 1, err
			}
			return "DONE", 0, err
		},
		"review-clean": func(s *appfactory.Service, dir string) (string, int, error) {
			why, err := s.ReviewWrote(dir)
			if why != "" {
				return "WRITTEN " + why, 1, err
			}
			return "CLEAN", 0, err
		},
		"delivered": func(s *appfactory.Service, dir string) (string, int, error) {
			why, err := s.NotDelivered(dir)
			if why != "" {
				return "PENDING " + why, 1, err
			}
			return "DELIVERED", 0, err
		},
		"task-base": func(s *appfactory.Service, dir string) (string, int, error) {
			sha, err := s.TaskBase(dir)
			return sha, 0, err
		},
		"review-verdict": func(s *appfactory.Service, dir string) (string, int, error) {
			answer, err := io.ReadAll(factoryStdin)
			if err != nil {
				return "", 0, err
			}
			approved, n, err := s.ReviewVerdict(dir, string(answer))
			if approved {
				return "APPROVED", 0, err
			}
			return fmt.Sprintf("REJECTED %d", n), 1, err
		},
		"review-budget": func(s *appfactory.Service, dir string) (string, int, error) {
			left, ok, err := s.ReviewBudget(dir)
			if !ok {
				return "EXHAUSTED", 1, err
			}
			return fmt.Sprintf("REMAINING %d", left), 0, err
		},
		"feedback": func(s *appfactory.Service, dir string) (string, int, error) {
			text, err := s.Feedback(dir)
			if text == "" {
				return "NONE", 0, err
			}
			return strings.TrimRight(text, "\n"), 0, err
		},
		"instruct": func(s *appfactory.Service, dir string) (string, int, error) {
			text, err := io.ReadAll(factoryStdin)
			if err != nil {
				return "", 0, err
			}
			ok, err := s.Instruct(dir, letter, string(text))
			if !ok {
				return "OTHER", 1, err
			}
			return "INSTRUCTED", 0, err
		},
		"stack": func(s *appfactory.Service, dir string) (string, int, error) {
			slices, err := s.Stack(dir)
			lines := make([]string, 0, len(slices))
			for _, l := range slices {
				lines = append(lines, strings.Join([]string{l.Branch, l.Base, l.Sha, l.Title}, "\t"))
			}
			return strings.Join(lines, "\n"), 0, err
		},
		"branch": func(s *appfactory.Service, dir string) (string, int, error) {
			name, err := s.Branch(dir)
			return name, 0, err
		},
	}
	var verb string
	var rest []string
	if len(args) > 0 {
		verb, rest = args[0], args[1:]
	}
	verdict, ok := verdicts[verb]
	if !ok {
		_, _ = fmt.Fprintln(stderr, usage)
		return 2
	}
	flags := flag.NewFlagSet("factory "+verb, flag.ContinueOnError)
	flags.SetOutput(stderr)
	repo := flags.String("repo", ".", "repository to read")
	flags.StringVar(&letter, "for", "", "letter of the gate's choice the text must start with")
	if err := flags.Parse(rest); err != nil {
		return 2
	}
	r := git.NewRepo()
	text, code, err := verdict(appfactory.New(r, appplan.New(fsys.New(), r)), *repo)
	if err != nil {
		_, _ = fmt.Fprintf(stdout, "ERROR %v\n", err)
		return 2
	}
	_, _ = fmt.Fprintln(stdout, text)
	return code
}
